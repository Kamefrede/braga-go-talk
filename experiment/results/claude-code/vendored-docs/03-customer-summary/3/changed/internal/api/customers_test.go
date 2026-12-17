package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"testing/synctest"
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
	if got.CustomerID != want.CustomerID || got.Name != want.Name || len(got.Balances) != len(want.Balances) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	for i := range want.Balances {
		if got.Balances[i] != want.Balances[i] {
			t.Errorf("balances[%d] = %v, want %v", i, got.Balances[i], want.Balances[i])
		}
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
	synctest.Test(t, func(t *testing.T) {
		const latency = time.Second
		st := store.Seeded()
		logger := slog.New(slog.DiscardHandler)
		s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		// cus-001 has four accounts; sequential calls would take 4s.
		if elapsed := time.Since(start); elapsed != latency {
			t.Errorf("summary took %v, want %v", elapsed, latency)
		}
	})
}
