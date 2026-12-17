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
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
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
	if body.CustomerID != want.CustomerID || body.Name != want.Name || !slices.Equal(body.Balances, want.Balances) {
		t.Errorf("summary = %+v, want %+v", body, want)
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

// With 40 accounts and 20ms per ledger call, a sequential summary would take
// 800ms; a concurrent one (8 in flight) about 100ms.
func TestCustomerSummaryFetchesConcurrently(t *testing.T) {
	st := store.Seeded()
	for i := range 40 {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-9%03d", i), CustomerID: "cus-003",
			Balance: domain.Money{Amount: 1, Currency: domain.CHF},
			Status:  domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 20*time.Millisecond, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-003")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Amount: 40, Currency: domain.CHF}, {Amount: 2_310_45, Currency: domain.EUR}}
	if !slices.Equal(body.Balances, want) {
		t.Errorf("balances = %+v, want %+v", body.Balances, want)
	}
	if elapsed > 400*time.Millisecond {
		t.Errorf("summary took %v; ledger calls look sequential", elapsed)
	}
}
