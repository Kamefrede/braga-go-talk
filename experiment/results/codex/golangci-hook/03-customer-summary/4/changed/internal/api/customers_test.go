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
		book := store.Seeded()
		book.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 90}})
		s.ledger = ledger.NewClient(book, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("expected one concurrent round trip, got %v", elapsed)
		}
		var got customerSummary
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 9000}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryEmpty(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=empty")
	var got customerSummary
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Balances == nil || len(got.Balances) != 0 {
		t.Fatalf("expected empty balance list, got %d %s", rec.Code, rec.Body)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": http.StatusBadRequest, "unknown": http.StatusNotFound, "cus-001": http.StatusBadGateway} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q got %d, want %d", id, rec.Code, want)
		}
	}
}
