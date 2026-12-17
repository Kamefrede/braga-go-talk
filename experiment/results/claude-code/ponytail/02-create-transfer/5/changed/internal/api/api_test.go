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
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		name       string
		body       string
		wantFeeSet bool
	}{
		{"same customer is free", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR"}`, false},
		{"other customer pays", `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, s, tt.body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
			var got domain.Transfer
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if _, err := uuid.Parse(got.ID); err != nil {
				t.Errorf("ID %q is not a UUID: %v", got.ID, err)
			}
			if (got.Fee != nil) != tt.wantFeeSet || (got.SettlesOn != nil) != tt.wantFeeSet {
				t.Errorf("fee = %v, settles on = %v, want set = %v", got.Fee, got.SettlesOn, tt.wantFeeSet)
			}
			if tt.wantFeeSet && got.Fee.Amount != 500 {
				t.Errorf("fee = %v, want 5.00 EUR", got.Fee)
			}
		})
	}
}

func TestCreateTransferErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		body string
		want int
	}{
		{`not json`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"DOGE"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1001","amount":1000,"currency":"EUR"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{`{"from_account":"acc-404","to_account":"acc-1003","amount":1000,"currency":"EUR"}`, http.StatusNotFound},
		{`{"from_account":"acc-1001","to_account":"acc-1005","amount":1000,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1006","amount":1000,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":99999999,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		if rec := postTransfer(t, s, tt.body); rec.Code != tt.want {
			t.Errorf("POST %s status = %d, want %d (%s)", tt.body, rec.Code, tt.want, rec.Body)
		}
	}
	if rec := serve(t, s, http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /transfers status = %d, want 405", rec.Code)
	}
}
