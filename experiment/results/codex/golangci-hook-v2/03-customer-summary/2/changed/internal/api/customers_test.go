package api

import (
	"encoding/json"
	"log/slog"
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
		log := slog.New(slog.DiscardHandler)
		balances := store.Seeded()
		balances.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Currency: domain.USD, Amount: 100}})
		s := NewServer(store.Seeded(), ledger.NewClient(balances, time.Second, log), log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("ledger calls took %v, want one round trip", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 8910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64100}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Fatalf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryTotals(t *testing.T) {
	s := newTestServer(t)
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	for id, want := range map[string][]domain.Money{
		"cus-001": {{Currency: domain.EUR, Amount: 133910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}},
		"empty":   {},
	} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || got.Balances == nil || !slices.Equal(got.Balances, want) {
			t.Errorf("%s: %s", id, rec.Body)
		}
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for id, want := range map[string]int{"": 400, "unknown": 404, "cus-001": 502} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("%q: status %d, want %d", id, rec.Code, want)
		}
	}
}
