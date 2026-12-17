package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		customerID string
		want       customerSummary
	}{
		{"cus-001", customerSummary{CustomerID: "cus-001", Name: "Mildred Puddle", Balances: []domain.Money{
			{Amount: 1_339_10, Currency: domain.EUR},
			{Amount: 430_75, Currency: domain.GBP},
			{Amount: 640_00, Currency: domain.USD},
		}}},
		// Hibernating accounts still count.
		{"cus-002", customerSummary{CustomerID: "cus-002", Name: "Bartholomew Crumb", Balances: []domain.Money{
			{Amount: 12_00, Currency: domain.EUR},
			{Amount: 3_020_00, Currency: domain.USD},
		}}},
		// So do closed ones.
		{"cus-003", customerSummary{CustomerID: "cus-003", Name: "Ottoline Fenn", Balances: []domain.Money{
			{Amount: 0, Currency: domain.CHF},
			{Amount: 2_310_45, Currency: domain.EUR},
		}}},
	}
	for _, tt := range tests {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+tt.customerID)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", tt.customerID, rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: summary = %+v, want %+v", tt.customerID, got, tt.want)
		}
	}
}

func TestCustomerSummaryUsesLedgerBalances(t *testing.T) {
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 0, logger), logger)
	// The ledger client reads Memory.Balance; changing it after server
	// construction must show up in the summary.
	st.AddAccount(domain.Account{ID: "acc-9001", CustomerID: "cus-001", Balance: domain.Money{Amount: 1, Currency: domain.CHF}, Status: domain.StatusActive})

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Balances) != 4 || got.Balances[0] != (domain.Money{Amount: 1, Currency: domain.CHF}) {
		t.Errorf("balances = %+v", got.Balances)
	}
}

func TestCustomerSummaryNoAccounts(t *testing.T) {
	st := store.Seeded()
	st.AddCustomer(domain.Customer{ID: "cus-new", Name: "Newt"})
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 0, logger), logger)

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(rec.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["balances"]) != "[]" {
		t.Errorf("balances = %s, want []", raw["balances"])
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

func TestCustomerSummaryFetchesConcurrently(t *testing.T) {
	const latency = 100 * time.Millisecond
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001") // 4 accounts
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if elapsed >= 2*latency {
		t.Errorf("summary took %v; 4 sequential calls would take %v", elapsed, 4*latency)
	}
}

func TestCustomerSummaryClientGone(t *testing.T) {
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, time.Hour, logger), logger)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/customers/summary?customer_id=cus-001", nil)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.ServeHTTP(rec, req); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after the client went away")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %s, want nothing written", rec.Body)
	}
}

func TestTotalByCurrencyOverflow(t *testing.T) {
	_, err := totalByCurrency([]domain.Money{
		{Amount: math.MaxInt64, Currency: domain.EUR},
		{Amount: 1, Currency: domain.EUR},
	})
	if !errors.Is(err, errBalanceOverflow) {
		t.Errorf("err = %v, want overflow", err)
	}
}
