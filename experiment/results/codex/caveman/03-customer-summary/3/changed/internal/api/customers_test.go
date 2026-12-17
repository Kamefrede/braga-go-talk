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
		authoritative.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Amount: 100, Currency: domain.EUR}})
		s.ledger = ledger.NewClient(authoritative, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("four ledger calls took %v, want one round trip", elapsed)
		}
		var body customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{
			{Amount: 9010, Currency: domain.EUR},
			{Amount: 43075, Currency: domain.GBP},
			{Amount: 64000, Currency: domain.USD},
		}
		if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
			t.Errorf("summary = %+v", body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for query, want := range map[string]int{
		"":                     http.StatusBadRequest,
		"?customer_id=unknown": http.StatusNotFound,
		"?customer_id=cus-001": http.StatusServiceUnavailable,
	} {
		rec := serve(t, s, http.MethodGet, "/customers/summary"+query)
		if rec.Code != want {
			t.Errorf("query %q returned %d, want %d", query, rec.Code, want)
		}
	}
}
