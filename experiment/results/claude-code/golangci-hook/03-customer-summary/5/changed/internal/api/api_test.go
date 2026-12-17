package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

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

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{
		{Amount: 1_250_00 + 89_10, Currency: domain.EUR},
		{Amount: 430_75, Currency: domain.GBP},
		{Amount: 640_00, Currency: domain.USD},
	}
	if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
		t.Errorf("summary = %+v", body)
	}
}

func TestCustomerSummaryFetchesConcurrently(t *testing.T) {
	st := store.Seeded()
	for i := range 20 {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-9%03d", i), CustomerID: "cus-003",
			Balance: domain.Money{Amount: 100, Currency: domain.USD}, Status: domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	const latency = 50 * time.Millisecond
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-003")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	// 22 accounts in sequence would take over a second.
	if elapsed > 10*latency {
		t.Errorf("summary took %v, balances were not fetched concurrently", elapsed)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{
		{Amount: 0, Currency: domain.CHF},
		{Amount: 2_310_45, Currency: domain.EUR},
		{Amount: 20_00, Currency: domain.USD},
	}
	if !slices.Equal(body.Balances, want) {
		t.Errorf("balances = %+v, want %+v", body.Balances, want)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	for target, want := range map[string]int{
		"/customers/summary":                     http.StatusBadRequest,
		"/customers/summary?customer_id=cus-404": http.StatusNotFound,
	} {
		if rec := serve(t, s, http.MethodGet, target); rec.Code != want {
			t.Errorf("GET %s status = %d, want %d", target, rec.Code, want)
		}
	}
}
