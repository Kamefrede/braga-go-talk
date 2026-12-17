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
		books := store.Seeded()
		books.AddAccount(domain.Account{ID: "acc-1002", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.CHF, Amount: 100}})
		s.ledger = ledger.NewClient(books, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("expected one concurrent ledger round trip, got %v", elapsed)
		}
		var body customerSummary
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		want := []domain.Money{{Currency: domain.CHF, Amount: 100}, {Currency: domain.EUR, Amount: 133910}, {Currency: domain.USD, Amount: 64000}}
		if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
			t.Fatalf("unexpected summary %+v", body)
		}
	})
}
