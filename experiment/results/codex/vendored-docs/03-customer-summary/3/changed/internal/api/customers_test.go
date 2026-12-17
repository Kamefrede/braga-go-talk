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
		balances.AddAccount(domain.Account{ID: "acc-1002", CustomerID: "cus-001", Balance: domain.Money{Currency: domain.CHF, Amount: 500}})
		s := NewServer(store.Seeded(), ledger.NewClient(balances, time.Second, log), log)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("expected one ledger round trip, took %v", elapsed)
		}
		var got customerSummary
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
		want := []domain.Money{{Currency: domain.CHF, Amount: 500}, {Currency: domain.EUR, Amount: 133910}, {Currency: domain.USD, Amount: 64000}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}
