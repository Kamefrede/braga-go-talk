package api

import (
	"encoding/json"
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
		s := newTestServer(t)
		balances := store.Seeded()
		balances.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 100}})
		s.ledger = ledger.NewClient(balances, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("expected one ledger round trip, took %v", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 9010}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
		if rec.Code != http.StatusOK || got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for query, want := range map[string]int{"": http.StatusBadRequest, "?customer_id=unknown": http.StatusNotFound, "?customer_id=cus-001": http.StatusBadGateway} {
		if rec := serve(t, s, http.MethodGet, "/customers/summary"+query); rec.Code != want {
			t.Errorf("query %q got %d, want %d", query, rec.Code, want)
		}
	}
}
