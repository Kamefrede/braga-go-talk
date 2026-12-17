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
		balances.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 90}})
		s.ledger = ledger.NewClient(balances, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("ledger calls took %v, want one round trip", elapsed)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 9000}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
		if rec.Code != http.StatusOK || got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Fatalf("status %d, summary %+v", rec.Code, got)
		}
	})
}
