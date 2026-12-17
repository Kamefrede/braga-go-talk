package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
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
	if got.CustomerID != want.CustomerID || got.Name != want.Name || !slices.Equal(got.Balances, want.Balances) {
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

func TestCustomerSummaryFetchesConcurrently(t *testing.T) {
	st := store.Seeded()
	const accounts = 2 * maxConcurrentLedgerCalls
	for i := range accounts {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-9%03d", i), CustomerID: "cus-003",
			Balance: domain.Money{Amount: 100, Currency: domain.CHF},
			Status:  domain.StatusActive,
		})
	}
	const latency = 50 * time.Millisecond
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-003")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	// 18 accounts sequentially would take ~900ms; in batches of 8, ~150ms.
	if elapsed > 8*latency {
		t.Errorf("summary took %v; ledger calls do not seem to run concurrently", elapsed)
	}
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Amount: accounts * 100, Currency: domain.CHF}, {Amount: 2_310_45, Currency: domain.EUR}}
	if !slices.Equal(got.Balances, want) {
		t.Errorf("balances = %+v, want %+v", got.Balances, want)
	}
}
