package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func decodeSummary(t *testing.T, s *Server, target string) customerSummary {
	t.Helper()
	rec := serve(t, s, http.MethodGet, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, body = %s", target, rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		customerID string
		name       string
		want       []domain.Money
	}{
		{"cus-001", "Mildred Puddle", []domain.Money{
			{Amount: 1_250_00 + 89_10, Currency: domain.EUR},
			{Amount: 430_75, Currency: domain.GBP},
			{Amount: 640_00, Currency: domain.USD},
		}},
		// Hibernating and closed accounts still count towards the totals.
		{"cus-002", "Bartholomew Crumb", []domain.Money{
			{Amount: 12_00, Currency: domain.EUR},
			{Amount: 3_020_00, Currency: domain.USD},
		}},
		{"cus-003", "Ottoline Fenn", []domain.Money{
			{Amount: 0, Currency: domain.CHF},
			{Amount: 2_310_45, Currency: domain.EUR},
		}},
	}
	for _, tt := range tests {
		got := decodeSummary(t, s, "/customers/summary?customer_id="+tt.customerID)
		if got.CustomerID != tt.customerID || got.Name != tt.name || !slices.Equal(got.Balances, tt.want) {
			t.Errorf("summary of %s = %+v, want name %q and balances %v", tt.customerID, got, tt.name, tt.want)
		}
	}
}

func TestCustomerSummaryWithoutAccounts(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "cus-new", Name: "Newt Arrival"})

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(rec.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["balances"]) != "[]" {
		t.Errorf("balances = %s, want []", raw["balances"])
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		target string
		want   int
	}{
		{"/customers/summary", http.StatusBadRequest},
		{"/customers/summary?customer_id=cus-404", http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
		}
	}
}

func TestCustomerSummaryFetchesBalancesConcurrently(t *testing.T) {
	const latency = 100 * time.Millisecond
	st := store.Seeded()
	for i := range 20 {
		st.AddAccount(domain.Account{
			ID: "acc-many-" + string(rune('a'+i)), CustomerID: "cus-001",
			Balance: domain.Money{Amount: 1, Currency: domain.CHF}, Status: domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	got := decodeSummary(t, s, "/customers/summary?customer_id=cus-001")
	elapsed := time.Since(start)

	// 24 accounts, at most maxConcurrentLedgerCalls at a time: 3 waves.
	// One after the other would take 24 round trips.
	if elapsed > 10*latency {
		t.Errorf("summary took %v, want well under %v", elapsed, 24*latency)
	}
	if got.Balances[0] != (domain.Money{Amount: 20, Currency: domain.CHF}) {
		t.Errorf("CHF total = %v, want 20", got.Balances[0])
	}
}
