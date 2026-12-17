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
	s := newTestServer(t)
	// Only the ledger sees this updated balance.
	st := store.Seeded()
	st.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Amount: 100, Currency: domain.EUR}})
	s.ledger = ledger.NewClient(st, 0, s.log)
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Amount: 9010, Currency: domain.EUR}, {Amount: 43075, Currency: domain.GBP}, {Amount: 64000, Currency: domain.USD}}
	if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
		t.Errorf("summary = %+v", got)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "cus-404": 404, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q status = %d, want %d", id, rec.Code, want)
		}
	}
}

func TestCustomerSummaryConcurrentBalances(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTestServer(t)
		s.ledger = ledger.NewClient(s.store, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); rec.Code != http.StatusOK || elapsed != time.Second {
			t.Fatalf("status = %d, elapsed = %v, want 200 in one ledger round trip", rec.Code, elapsed)
		}
	})
}
