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
		s.ledger = ledger.NewClient(store.Seeded(), time.Second, s.log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("summary took %s, want one ledger round trip", elapsed)
		}
		var got customerSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{
			{Currency: domain.EUR, Amount: 133910},
			{Currency: domain.GBP, Amount: 43075},
			{Currency: domain.USD, Amount: 64000},
		}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("unexpected summary: %s", rec.Body)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for query, want := range map[string]int{
		"":                     http.StatusBadRequest,
		"?customer_id=unknown": http.StatusNotFound,
		"?customer_id=cus-001": http.StatusBadGateway,
	} {
		rec := serve(t, s, http.MethodGet, "/customers/summary"+query)
		if rec.Code != want {
			t.Errorf("query %q: status = %d, want %d", query, rec.Code, want)
		}
	}
}
