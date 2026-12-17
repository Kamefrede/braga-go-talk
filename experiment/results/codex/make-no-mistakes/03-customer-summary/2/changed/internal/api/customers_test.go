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
		st := store.Seeded()
		balances := store.NewMemory()
		for id, money := range map[string]domain.Money{
			"acc-1001": {Currency: domain.USD, Amount: 100},
			"acc-1002": {Currency: domain.CHF, Amount: 50},
			"acc-1003": {Currency: domain.USD, Amount: 25},
			"acc-1007": {Currency: domain.CHF, Amount: 10},
		} {
			balances.AddAccount(domain.Account{ID: id, CustomerID: "cus-001", Balance: money})
		}
		logger := slog.New(slog.DiscardHandler)
		s := NewServer(st, ledger.NewClient(balances, time.Second, logger), logger)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("summary took %v, want one ledger round trip", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.CHF, Amount: 60}, {Currency: domain.USD, Amount: 125}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("unexpected summary: %+v", got)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for query, want := range map[string]int{
		"":                     http.StatusBadRequest,
		"?customer_id=unknown": http.StatusNotFound,
		"?customer_id=cus-001": http.StatusInternalServerError,
	} {
		rec := serve(t, s, http.MethodGet, "/customers/summary"+query)
		if rec.Code != want {
			t.Errorf("query %q: status %d, want %d", query, rec.Code, want)
		}
	}
}
