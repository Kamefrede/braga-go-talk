package api

import (
	"encoding/json"
	"fmt"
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
		book := store.Seeded()
		for i := range 20 {
			a := domain.Account{ID: fmt.Sprintf("extra-%d", i), CustomerID: "cus-001", Status: domain.StatusClosed}
			s.store.AddAccount(a)
			a.Balance = domain.Money{Amount: 10, Currency: domain.CHF}
			book.AddAccount(a)
		}
		s.ledger = ledger.NewClient(book, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		if elapsed := time.Since(start); elapsed >= 23*time.Second {
			t.Errorf("ledger calls took %v, expected concurrent requests", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Amount: 200, Currency: domain.CHF}, {Amount: 133910, Currency: domain.EUR}, {Amount: 43075, Currency: domain.GBP}, {Amount: 64000, Currency: domain.USD}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryEmptyAndErrors(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, status := range map[string]int{"": 400, "unknown": 404, "empty": 200, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != status {
			t.Errorf("customer %q: status %d, want %d", id, rec.Code, status)
		}
		if id == "empty" {
			var got customerSummary
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Balances == nil || len(got.Balances) != 0 {
				t.Errorf("expected empty balances array, got %s", rec.Body)
			}
		}
	}
}
