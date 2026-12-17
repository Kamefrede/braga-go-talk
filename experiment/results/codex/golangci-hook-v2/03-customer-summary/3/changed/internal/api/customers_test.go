package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logger := slog.New(slog.DiscardHandler)
		balances := store.NewMemory()
		for id, money := range map[string]domain.Money{
			"acc-1001": {Currency: domain.USD, Amount: 100},
			"acc-1002": {Currency: domain.CHF, Amount: 50},
			"acc-1003": {Currency: domain.USD, Amount: 20},
			"acc-1007": {Currency: domain.CHF, Amount: 10},
		} {
			balances.AddAccount(domain.Account{ID: id, CustomerID: "cus-001", Balance: money})
		}
		s := NewServer(store.Seeded(), ledger.NewClient(balances, time.Second, logger), logger)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("expected one ledger round trip, took %v", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var body customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.CHF, Amount: 60}, {Currency: domain.USD, Amount: 120}}
		if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
			t.Errorf("summary = %+v", body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(store.Seeded(), ledger.NewClient(store.NewMemory(), 0, logger), logger)
	for id, want := range map[string]int{"": http.StatusBadRequest, "missing": http.StatusNotFound, "cus-001": http.StatusBadGateway} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q: status %d, want %d", id, rec.Code, want)
		}
	}
}
