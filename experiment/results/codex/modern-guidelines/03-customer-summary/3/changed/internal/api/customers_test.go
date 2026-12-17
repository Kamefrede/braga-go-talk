package api

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"testing"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	const path = "/customers/summary?customer_id=cus-001"
	st := store.NewMemory()
	s.ledger = ledger.NewClient(st, 0, s.log)
	if rec := serve(t, s, http.MethodGet, path); rec.Code != http.StatusBadGateway {
		t.Fatalf("missing ledger accounts: status %d", rec.Code)
	}
	for i, id := range []string{"acc-1001", "acc-1002", "acc-1003", "acc-1007"} {
		currency := domain.GBP
		if i == 1 {
			currency = domain.EUR
		}
		st.AddAccount(domain.Account{ID: id, CustomerID: "cus-001", Balance: domain.Money{Currency: currency, Amount: 10}})
	}
	rec := serve(t, s, http.MethodGet, path)
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Currency: domain.EUR, Amount: 10}, {Currency: domain.GBP, Amount: 30}}
	if rec.Code != http.StatusOK || got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
}
