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

func TestCustomerSummaryConcurrentBalances(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTestServer(t)
		books := store.Seeded()
		books.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.USD, Amount: 123}})
		s.ledger = ledger.NewClient(books, time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("expected one concurrent round trip, took %v", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 8910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64123}}
		if rec.Code != 200 || got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
		}
	})
}

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	const path = "/customers/summary?customer_id="
	for id, status := range map[string]int{"": 400, "missing": 404} {
		if rec := serve(t, s, http.MethodGet, path+id); rec.Code != status {
			t.Errorf("%q: status %d, want %d", id, rec.Code, status)
		}
	}
	rec := serve(t, s, http.MethodGet, path+"cus-001")
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Balances, []domain.Money{{Currency: domain.EUR, Amount: 133910}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}) {
		t.Fatal(rec.Body)
	}
	s.store.AddCustomer(domain.Customer{ID: "empty"})
	rec = serve(t, s, http.MethodGet, path+"empty")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Balances == nil || len(got.Balances) != 0 {
		t.Fatal(rec.Body)
	}
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	if rec = serve(t, s, http.MethodGet, path+"cus-001"); rec.Code != 503 {
		t.Fatal(rec.Body)
	}
}
