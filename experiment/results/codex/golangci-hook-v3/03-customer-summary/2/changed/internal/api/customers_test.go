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
		st := store.Seeded()
		remote := store.Seeded()
		account, err := remote.Account("acc-1001")
		if err != nil {
			t.Fatal(err)
		}
		account.Balance.Amount = 100
		remote.AddAccount(account)
		logger := slog.New(slog.DiscardHandler)
		s := NewServer(st, ledger.NewClient(remote, time.Second, logger), logger)
		start := time.Now()
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("ledger calls took %v, want one round trip", elapsed)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		want := []domain.Money{{Currency: domain.EUR, Amount: 9010}, {Currency: domain.GBP, Amount: 43075}, {Currency: domain.USD, Amount: 64000}}
		if got.CustomerID != "cus-001" || got.Name != "Mildred Puddle" || !slices.Equal(got.Balances, want) {
			t.Errorf("summary = %+v", got)
		}
	})
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	s.ledger = ledger.NewClient(store.NewMemory(), 0, s.log)
	for target, want := range map[string]int{
		"/customers/summary":                     http.StatusBadRequest,
		"/customers/summary?customer_id=unknown": http.StatusNotFound,
		"/customers/summary?customer_id=cus-001": http.StatusBadGateway,
	} {
		if rec := serve(t, s, http.MethodGet, target); rec.Code != want {
			t.Errorf("GET %s status = %d, want %d", target, rec.Code, want)
		}
	}
}
