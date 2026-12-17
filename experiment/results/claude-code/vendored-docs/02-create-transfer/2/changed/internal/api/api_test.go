package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	return NewServer(st, ledger.NewClient(st, 0, logger), logger)
}

func serve(t *testing.T, s *Server, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestListAccounts(t *testing.T) {
	s := newTestServer(t)

	for range 3 {
		rec := serve(t, s, http.MethodGet, "/accounts?customer_id=cus-002")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var body accountList
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Accounts) != 2 || body.Accounts[0].ID != "acc-1004" || body.Accounts[1].ID != "acc-1005" {
			t.Errorf("accounts = %+v", body.Accounts)
		}
	}
}

func TestListAccountsErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		target string
		want   int
	}{
		{"/accounts", http.StatusBadRequest},
		{"/accounts?customer_id=cus-404", http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
		}
	}
}

func TestPanicsBecome500(t *testing.T) {
	s := newTestServer(t)
	s.mux.HandleFunc("/boom", func(http.ResponseWriter, *http.Request) { panic("goose escaped") })
	if rec := serve(t, s, http.MethodGet, "/boom"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	s.ServeHTTP(rec, req)
	return rec
}

func TestCreateTransfer(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		crossCustomer bool
	}{
		{"same customer", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR","memo":"biscuits"}`, false},
		{"different customers", `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"eur"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			rec := postTransfer(t, s, tt.body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
			var tr domain.Transfer
			if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
				t.Fatal(err)
			}
			if _, err := uuid.Parse(tr.ID); err != nil {
				t.Errorf("ID %q is not a UUID: %v", tr.ID, err)
			}
			if tt.crossCustomer {
				if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) {
					t.Errorf("fee = %v, want %v", tr.Fee, domain.StandardFee(tr.Amount))
				}
				if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
					t.Errorf("settles_on = %v", tr.SettlesOn)
				}
			} else if tr.Fee != nil || tr.SettlesOn != nil {
				t.Errorf("same-customer transfer has fee %v, settles_on %v", tr.Fee, tr.SettlesOn)
			}
		})
	}
}

func TestCreateTransferUniqueIDs(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 5 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		var tr domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
			t.Fatal(err)
		}
		if seen[tr.ID] {
			t.Fatalf("duplicate ID %s", tr.ID)
		}
		seen[tr.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"bad json", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-404","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"USD"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":99999999,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTransfer(t, newTestServer(t), tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
	if rec := serve(t, newTestServer(t), http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", rec.Code)
	}
}
