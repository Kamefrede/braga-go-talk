package api

import (
	"encoding/json"
	"net/http"
	"reflect"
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
		authoritative.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 100}})
		s.ledger = ledger.NewClient(authoritative, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("expected one ledger round trip, got %v", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := customerSummary{CustomerID: "cus-001", Name: "Mildred Puddle", Balances: []domain.Money{
			{Currency: domain.EUR, Amount: 9010},
			{Currency: domain.GBP, Amount: 43075},
			{Currency: domain.USD, Amount: 64000},
		}}
		if rec.Code != http.StatusOK || !reflect.DeepEqual(got, want) {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "unknown": 404, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q got %d, want %d", id, rec.Code, want)
		}
	}
}
