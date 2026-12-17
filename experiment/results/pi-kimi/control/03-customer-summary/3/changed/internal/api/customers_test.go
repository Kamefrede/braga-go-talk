package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"reflect"
	"testing"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	st := store.Seeded()
	ledgerStore := store.NewMemory()
	ledgerStore.AddAccount(domain.Account{ID: "acc-1001", Balance: domain.Money{Amount: 100, Currency: domain.EUR}})
	ledgerStore.AddAccount(domain.Account{ID: "acc-1002", Balance: domain.Money{Amount: 200, Currency: domain.GBP}})
	ledgerStore.AddAccount(domain.Account{ID: "acc-1003", Balance: domain.Money{Amount: 300, Currency: domain.EUR}})
	ledgerStore.AddAccount(domain.Account{ID: "acc-1007", Balance: domain.Money{Amount: 400, Currency: domain.USD}})
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(ledgerStore, 0, logger), logger)

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := customerSummary{
		CustomerID: "cus-001",
		Name:       "Mildred Puddle",
		Balances: []domain.Money{
			{Amount: 400, Currency: domain.EUR},
			{Amount: 200, Currency: domain.GBP},
			{Amount: 400, Currency: domain.USD},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		target string
		want   int
	}{
		{"/customers/summary", http.StatusBadRequest},
		{"/customers/summary?customer_id=cus-404", http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
		}
	}
}
