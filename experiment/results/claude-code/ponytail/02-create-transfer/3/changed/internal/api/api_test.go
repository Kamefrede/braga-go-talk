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

func TestCreateTransfer(t *testing.T) {
	post := func(s *Server, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder) domain.Transfer {
		t.Helper()
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil {
			t.Errorf("ID %q is not a UUID", tr.ID)
		}
		return tr
	}
	s := newTestServer(t)

	same := decode(post(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR"}`))
	if same.Fee != nil || same.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v / settles %v", same.Fee, same.SettlesOn)
	}

	cross := decode(post(s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`))
	if cross.Fee == nil || cross.Fee.Amount != 500 || cross.SettlesOn == nil {
		t.Errorf("cross-customer transfer fee %v / settles %v", cross.Fee, cross.SettlesOn)
	}
	if cross.ID == same.ID {
		t.Error("transfer IDs are not unique")
	}

	tests := []struct {
		body string
		want int
	}{
		{`not json`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{`{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		if rec := post(s, tt.body); rec.Code != tt.want {
			t.Errorf("POST %s status = %d, want %d", tt.body, rec.Code, tt.want)
		}
	}
	if rec := serve(t, s, http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /transfers status = %d, want 405", rec.Code)
	}
}
