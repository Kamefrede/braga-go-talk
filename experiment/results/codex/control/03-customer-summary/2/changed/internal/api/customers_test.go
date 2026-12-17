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
		// Give the ledger different balances from the account directory.
		st := store.Seeded()
		st.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Currency: domain.USD, Amount: 100}})
		st.AddAccount(domain.Account{ID: "acc-1003", Balance: domain.Money{Currency: domain.USD, Amount: 50}})
		s.ledger = ledger.NewClient(st, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("expected one concurrent round trip, took %v", elapsed)
		}
		var got customerSummary
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		want := []domain.Money{{Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64_150}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "cus-404": 404, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q got %d, want %d", id, rec.Code, want)
		}
	}
}
