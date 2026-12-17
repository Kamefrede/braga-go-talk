package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := customerSummary{
		CustomerID: "cus-001",
		Name:       "Mildred Puddle",
		Balances: []domain.Money{
			{Amount: 1_339_10, Currency: domain.EUR},
			{Amount: 430_75, Currency: domain.GBP},
			{Amount: 640_00, Currency: domain.USD},
		},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("summary = %+v, want %+v", got, want)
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
			ID: fmt.Sprintf("acc-9%03d", i), CustomerID: "cus-002",
			Balance: domain.Money{Amount: 1, Currency: domain.CHF}, Status: domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-002")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	// 22 accounts at 8 in flight need 3 round trips; sequentially it'd be 22.
	if elapsed > 8*latency {
		t.Errorf("took %v, balances do not seem to be fetched concurrently", elapsed)
	}
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Balances) != 3 || got.Balances[0] != (domain.Money{Amount: 20, Currency: domain.CHF}) {
		t.Errorf("balances = %+v", got.Balances)
	}
}

func TestCustomerSummaryLedgerFailure(t *testing.T) {
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	// The ledger reads from a store that doesn't know cus-001's accounts.
	s := NewServer(st, ledger.NewClient(store.NewMemory(), 0, logger), logger)
	if rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
}
