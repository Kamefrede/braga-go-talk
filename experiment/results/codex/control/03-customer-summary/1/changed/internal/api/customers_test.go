package api

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := slog.New(slog.DiscardHandler)
		st := store.Seeded()
		// Only the ledger has the updated USD balance.
		balances := store.Seeded()
		balances.AddAccount(domain.Account{ID: "acc-1002", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.USD, Amount: 42}})
		s := NewServer(st, ledger.NewClient(balances, time.Second, log), log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("expected one ledger round trip, got %v", elapsed)
		}
		const want = `{"customer_id":"cus-001","name":"Mildred Puddle","balances":[{"amount":133910,"currency":"EUR"},{"amount":64042,"currency":"USD"}]}`
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
	})
}

func TestCustomerSummaryEdgeCases(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "unknown": 404, "empty": 200, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want || (id == "empty" && !strings.Contains(rec.Body.String(), `"balances":[]`)) {
			t.Errorf("customer %q: status = %d, body = %s", id, rec.Code, rec.Body)
		}
	}
}
