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
	// Give the ledger a different balance from the account listing.
	st := store.Seeded()
	st.AddAccount(domain.Account{ID: "acc-1001", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.EUR, Amount: 100}})
	s.ledger = ledger.NewClient(st, 0, s.log)
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got customerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []domain.Money{{Currency: domain.EUR, Amount: 9010}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
	if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
		t.Errorf("summary = %+v", got)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for target, want := range map[string]int{
		"/customers/summary":                     http.StatusBadRequest,
		"/customers/summary?customer_id=unknown": http.StatusNotFound,
		"/customers/summary?customer_id=cus-001": http.StatusServiceUnavailable,
	} {
		if rec := serve(t, s, http.MethodGet, target); rec.Code != want {
			t.Errorf("GET %s status = %d, want %d", target, rec.Code, want)
		}
	}
}
