package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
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
		name       string
		want       []domain.Money
	}{
		{"cus-001", "Mildred Puddle", []domain.Money{
			{Amount: 1_339_10, Currency: domain.EUR},
			{Amount: 430_75, Currency: domain.GBP},
			{Amount: 640_00, Currency: domain.USD},
		}},
		// Hibernating and closed accounts still count.
		{"cus-002", "Bartholomew Crumb", []domain.Money{
			{Amount: 12_00, Currency: domain.EUR},
			{Amount: 3_020_00, Currency: domain.USD},
		}},
		{"cus-003", "Ottoline Fenn", []domain.Money{
			{Amount: 0, Currency: domain.CHF},
			{Amount: 2_310_45, Currency: domain.EUR},
		}},
	}
	for _, tt := range tests {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+tt.customerID)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", tt.customerID, rec.Code, rec.Body)
		}
		var body customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.CustomerID != tt.customerID || body.Name != tt.name || !slices.Equal(body.Balances, tt.want) {
			t.Errorf("%s: summary = %+v, want balances %+v", tt.customerID, body, tt.want)
		}
	}
}

func TestCustomerSummaryWithoutAccounts(t *testing.T) {
	st := store.NewMemory()
	st.AddCustomer(domain.Customer{ID: "cus-new", Name: "Newcomer"})
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 0, logger), logger)

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if got := string(body["balances"]); got != "[]" {
		t.Errorf("balances = %s, want []", got)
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
	const accounts = 20
	const latency = 50 * time.Millisecond
	st := store.NewMemory()
	st.AddCustomer(domain.Customer{ID: "cus-many", Name: "Many Pockets"})
	for i := range accounts {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-%d", i), CustomerID: "cus-many",
			Balance: domain.Money{Amount: 100, Currency: domain.EUR}, Status: domain.StatusActive,
		})
	}
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, latency, logger), logger)

	start := time.Now()
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-many")
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if want := []domain.Money{{Amount: 100 * accounts, Currency: domain.EUR}}; !slices.Equal(body.Balances, want) {
		t.Errorf("balances = %+v, want %+v", body.Balances, want)
	}
	// Sequential would take accounts*latency (1s); batches of
	// maxConcurrentLedgerCalls take ceil(20/8)*50ms = 150ms.
	if limit := accounts * latency / 2; elapsed > limit {
		t.Errorf("summary took %v, want well under %v", elapsed, accounts*latency)
	}
}

func TestTotalByCurrencyOverflow(t *testing.T) {
	_, err := totalByCurrency([]domain.Money{
		{Amount: math.MaxInt64, Currency: domain.EUR},
		{Amount: 1, Currency: domain.EUR},
	})
	if err == nil {
		t.Error("totalByCurrency succeeded, want an overflow error")
	}
}
