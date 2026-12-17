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
		authoritative := store.Seeded()
		authoritative.AddAccount(domain.Account{ID: "acc-1003", Balance: domain.Money{Amount: 1, Currency: domain.EUR}})
		s.ledger = ledger.NewClient(authoritative, time.Second, s.log)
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
		want := []domain.Money{
			{Amount: 125001, Currency: domain.EUR},
			{Amount: 43075, Currency: domain.GBP},
			{Amount: 64000, Currency: domain.USD},
		}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": http.StatusBadRequest, "cus-404": http.StatusNotFound, "cus-001": http.StatusBadGateway} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q: status %d, want %d", id, rec.Code, want)
		}
	}
}
