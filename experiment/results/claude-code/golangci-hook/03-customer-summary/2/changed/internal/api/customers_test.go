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
	const latency = 50 * time.Millisecond
	const accounts = 2 * maxLedgerCalls

	st := store.NewMemory()
	st.AddCustomer(domain.Customer{ID: "cus-busy", Name: "Busy Bee"})
	for i := range accounts {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-%d", i), CustomerID: "cus-busy",
			Balance: domain.Money{Amount: 100, Currency: domain.EUR},
			Status:  domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-busy")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if want := []domain.Money{{Amount: 100 * accounts, Currency: domain.EUR}}; !slices.Equal(got.Balances, want) {
		t.Errorf("balances = %+v, want %+v", got.Balances, want)
	}
	// Sequentially this would take accounts*latency (800ms); with
	// maxLedgerCalls in flight it takes about two round trips.
	if limit := accounts * latency / 2; elapsed >= limit {
		t.Errorf("summary took %v, want well under %v", elapsed, limit)
	}
}
