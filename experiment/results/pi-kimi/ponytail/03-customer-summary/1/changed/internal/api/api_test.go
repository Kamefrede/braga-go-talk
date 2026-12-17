package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestCustomerSummary(t *testing.T) {
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 80*time.Millisecond, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" {
		t.Errorf("customer = %s (%s)", body.Name, body.CustomerID)
	}
	want := []struct {
		currency string
		amount   int64
	}{{"EUR", 133_910}, {"GBP", 43_075}, {"USD", 64_000}}
	if len(body.Balances) != len(want) {
		t.Fatalf("balances = %+v", body.Balances)
	}
	for i, expected := range want {
		if string(body.Balances[i].Currency) != expected.currency || body.Balances[i].Amount != expected.amount {
			t.Errorf("balance %d = %+v, want %d %s", i, body.Balances[i], expected.amount, expected.currency)
		}
	}
	if elapsed >= 250*time.Millisecond {
		t.Errorf("summary took %s; ledger balances were not fetched concurrently", elapsed)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	for _, tt := range []struct {
		target string
		want   int
	}{
		{"/customers/summary", http.StatusBadRequest},
		{"/customers/summary?customer_id=cus-404", http.StatusNotFound},
	} {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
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
