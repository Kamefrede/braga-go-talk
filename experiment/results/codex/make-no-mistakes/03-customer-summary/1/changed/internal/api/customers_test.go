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
		books := store.NewMemory()
		books.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Currency: domain.USD, Amount: 100}})
		books.AddAccount(domain.Account{ID: "acc-1002", Balance: domain.Money{Currency: domain.CHF, Amount: 50}})
		books.AddAccount(domain.Account{ID: "acc-1003", Balance: domain.Money{Currency: domain.USD, Amount: -20}})
		books.AddAccount(domain.Account{ID: "acc-1007", Balance: domain.Money{Currency: domain.CHF, Amount: 5}})
		s.ledger = ledger.NewClient(books, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("elapsed = %v, want one ledger round trip", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.CHF, Amount: 55}, {Currency: domain.USD, Amount: 80}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryNoAccounts(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=empty")
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || got.Balances == nil || len(got.Balances) != 0 {
		t.Errorf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": http.StatusBadRequest, "unknown": http.StatusNotFound, "cus-001": http.StatusServiceUnavailable} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q status = %d, want %d", id, rec.Code, want)
		}
	}
}
