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
		books.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Currency: domain.EUR, Amount: 90}})
		s.ledger = ledger.NewClient(books, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("ledger calls took %v, want one round trip", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var body customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 9000}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
		if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" || !slices.Equal(body.Balances, want) {
			t.Errorf("unexpected summary %+v", body)
		}
	})
}

func TestCustomerSummaryNoAccounts(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=empty")
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || body.Balances == nil || len(body.Balances) != 0 {
		t.Errorf("status %d, balances %#v", rec.Code, body.Balances)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": http.StatusBadRequest, "unknown": http.StatusNotFound, "cus-001": http.StatusBadGateway} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q: status %d, want %d", id, rec.Code, want)
		}
	}
}
