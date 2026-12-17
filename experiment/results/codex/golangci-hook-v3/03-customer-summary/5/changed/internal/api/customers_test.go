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
		balances.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Currency: domain.USD, Amount: 42}})
		s.ledger = ledger.NewClient(balances, time.Second, s.log)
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
		want := []domain.Money{{Currency: domain.EUR, Amount: 8910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64042}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("unexpected summary: %+v", got)
		}
	})
}

func TestCustomerSummaryTotals(t *testing.T) {
	s := newTestServer(t)
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Currency: domain.EUR, Amount: 133910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
	if !slices.Equal(got.Balances, want) {
		t.Errorf("balances = %+v, want %+v", got.Balances, want)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "cus-404": 404, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q: status %d, want %d", id, rec.Code, want)
		}
	}
}
