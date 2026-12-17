package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"grumblewick/internal/domain"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	// Keep the original seeded ledger, but change the store's copy.
	s.store = store.Seeded()
	s.store.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 1}})
	s.store.AddCustomer(domain.Customer{ID: "empty", Name: "No Accounts"})
	for _, tc := range []customerSummary{
		{CustomerID: "cus-001", Name: "Mildred Puddle", Balances: []domain.Money{
			{Currency: domain.EUR, Amount: 133910},
			{Currency: domain.GBP, Amount: 43075},
			{Currency: domain.USD, Amount: 64000},
		}},
		{CustomerID: "empty", Name: "No Accounts", Balances: []domain.Money{}},
	} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+tc.CustomerID)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.CustomerID != tc.CustomerID || got.Name != tc.Name || got.Balances == nil || !slices.Equal(got.Balances, tc.Balances) {
			t.Errorf("summary = %+v, want %+v", got, tc)
		}
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.store = store.Seeded()
	s.store.AddAccount(domain.Account{ID: "missing-from-ledger", CustomerID: "cus-001"})
	for id, want := range map[string]int{"": http.StatusBadRequest, "unknown": http.StatusNotFound, "cus-001": http.StatusBadGateway} {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+id)
		if rec.Code != want {
			t.Errorf("customer %q status = %d, want %d", id, rec.Code, want)
		}
	}
}
