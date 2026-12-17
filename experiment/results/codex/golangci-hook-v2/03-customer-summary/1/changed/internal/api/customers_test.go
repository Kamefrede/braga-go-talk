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
		// Change only the ledger so store balances would give a different total and order.
		st := store.Seeded()
		st.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.GBP, Amount: 25}})
		s.ledger = ledger.NewClient(st, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("summary took %v, want one ledger round trip", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var body customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 8910}, {Currency: domain.GBP, Amount: 43100}, {Currency: domain.USD, Amount: 64000}}
		if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
			t.Errorf("summary = %+v", body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": http.StatusBadRequest, "unknown": http.StatusNotFound, "cus-001": http.StatusServiceUnavailable} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q: status = %d, want %d", id, rec.Code, want)
		}
	}
}
