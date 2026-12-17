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
	balances := store.NewMemory()
	s.ledger = ledger.NewClient(balances, 0, s.log)
	const url = "/customers/summary?customer_id=cus-001"
	if rec := serve(t, s, http.MethodGet, url); rec.Code != http.StatusBadGateway {
		t.Fatalf("missing ledger accounts: status = %d", rec.Code)
	}
	for id, money := range map[string]domain.Money{
		"acc-1001": {Currency: domain.USD, Amount: 10},
		"acc-1002": {Currency: domain.CHF, Amount: 15},
		"acc-1003": {Currency: domain.USD, Amount: 20},
		"acc-1007": {Currency: domain.USD, Amount: 5},
	} {
		balances.AddAccount(domain.Account{ID: id, CustomerID: "cus-001", Balance: money})
	}
	rec := serve(t, s, http.MethodGet, url)
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Currency: domain.CHF, Amount: 15}, {Currency: domain.USD, Amount: 35}}
	if rec.Code != http.StatusOK || got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}
