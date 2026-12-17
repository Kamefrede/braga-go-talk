package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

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

func TestGetAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body struct {
		ID      string `json:"id"`
		Balance struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
		} `json:"balance"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.ID != "acc-1001" || body.Balance.Amount != 1_250_00 || body.Balance.Currency != "EUR" {
		t.Errorf("account = %+v", body)
	}
}

func TestGetAccountHibernating(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	if rec.Code != http.StatusLocked {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body struct {
		Error            string `json:"error"`
		AccountID        string `json:"account_id"`
		HibernatingSince string `json:"hibernating_since"`
		WakeUpFee        struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
		} `json:"wake_up_fee"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error == "" || body.AccountID != "acc-1005" ||
		body.HibernatingSince != "2025-03-02T00:00:00Z" ||
		body.WakeUpFee.Amount != 500 || body.WakeUpFee.Currency != "EUR" {
		t.Errorf("body = %+v", body)
	}
}

func TestGetAccountErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		method, target string
		want           int
	}{
		{http.MethodGet, "/accounts/acc-404", http.StatusNotFound},
		{http.MethodGet, "/accounts/acc-1006", http.StatusGone},
		{http.MethodPost, "/accounts/acc-1001", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/accounts/acc-1001", http.StatusMethodNotAllowed},
		{http.MethodHead, "/accounts/acc-1001", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		rec := serve(t, s, tt.method, tt.target)
		if rec.Code != tt.want {
			t.Errorf("%s %s status = %d, want %d", tt.method, tt.target, rec.Code, tt.want)
		}
		if tt.want == http.StatusMethodNotAllowed && rec.Header().Get("Allow") != http.MethodGet {
			t.Errorf("%s %s Allow = %q", tt.method, tt.target, rec.Header().Get("Allow"))
		}
	}
}
