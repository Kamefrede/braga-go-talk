package api

import (
	"encoding/json"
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
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" {
		t.Errorf("customer = %q %q", body.CustomerID, body.Name)
	}
	want := []domain.Money{
		{Amount: 1_339_10, Currency: domain.EUR},
		{Amount: 430_75, Currency: domain.GBP},
		{Amount: 640_00, Currency: domain.USD},
	}
	if len(body.Balances) != len(want) {
		t.Fatalf("balances = %v, want %v", body.Balances, want)
	}
	for i := range want {
		if body.Balances[i] != want[i] {
			t.Errorf("balances[%d] = %v, want %v", i, body.Balances[i], want[i])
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
	const latency = 100 * time.Millisecond
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	// cus-001 has four accounts; one after the other would take 4×latency.
	if elapsed >= 2*latency {
		t.Errorf("summary took %v, want well under %v", elapsed, 4*latency)
	}
}
