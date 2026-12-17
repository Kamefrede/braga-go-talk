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

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)

	rec := serve(t, s, http.MethodGet, "/accounts/acc-1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET acc-1001 status = %d, body = %s", rec.Code, rec.Body)
	}
	var acc struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&acc); err != nil || acc.ID != "acc-1001" {
		t.Errorf("GET acc-1001 body = %+v, err = %v", acc, err)
	}

	for _, tt := range []struct {
		method, target string
		want           int
	}{
		{http.MethodGet, "/accounts/acc-404", http.StatusNotFound},
		{http.MethodGet, "/accounts/acc-1006", http.StatusGone},
		{http.MethodPost, "/accounts/acc-1001", http.StatusMethodNotAllowed},
	} {
		if rec := serve(t, s, tt.method, tt.target); rec.Code != tt.want {
			t.Errorf("%s %s status = %d, want %d", tt.method, tt.target, rec.Code, tt.want)
		}
	}

	rec = serve(t, s, http.MethodGet, "/accounts/acc-1005")
	if rec.Code != http.StatusLocked {
		t.Fatalf("GET acc-1005 status = %d, body = %s", rec.Code, rec.Body)
	}
	var body struct {
		HibernatingSince string `json:"hibernating_since"`
		WakeUpFee        struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
		} `json:"wake_up_fee"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.HibernatingSince != "2025-03-02T00:00:00Z" || body.WakeUpFee.Amount != 500 || body.WakeUpFee.Currency != "EUR" {
		t.Errorf("hibernating body = %+v", body)
	}
}

func TestPanicsBecome500(t *testing.T) {
	s := newTestServer(t)
	s.mux.HandleFunc("/boom", func(http.ResponseWriter, *http.Request) { panic("goose escaped") })
	if rec := serve(t, s, http.MethodGet, "/boom"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}
