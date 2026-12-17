package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
	tests := []struct {
		customerID string
		wantName   string
		want       []domain.Money
	}{
		{"cus-001", "Mildred Puddle", []domain.Money{
			{Amount: 1_339_10, Currency: domain.EUR},
			{Amount: 430_75, Currency: domain.GBP},
			{Amount: 640_00, Currency: domain.USD},
		}},
		// Hibernating accounts still count.
		{"cus-002", "Bartholomew Crumb", []domain.Money{
			{Amount: 12_00, Currency: domain.EUR},
			{Amount: 3_020_00, Currency: domain.USD},
		}},
		// So do closed ones, even when empty.
		{"cus-003", "Ottoline Fenn", []domain.Money{
			{Amount: 0, Currency: domain.CHF},
			{Amount: 2_310_45, Currency: domain.EUR},
		}},
	}
	s := newTestServer(t)
	for _, tt := range tests {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id="+tt.customerID)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", tt.customerID, rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.CustomerID != tt.customerID || got.Name != tt.wantName || !reflect.DeepEqual(got.Balances, tt.want) {
			t.Errorf("%s: summary = %+v", tt.customerID, got)
		}
	}
}

func TestCustomerSummaryWithoutAccounts(t *testing.T) {
	st := store.Seeded()
	st.AddCustomer(domain.Customer{ID: "cus-new", Name: "Newt"})
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, 0, logger), logger)

	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if want := `{"customer_id":"cus-new","name":"Newt","balances":[]}` + "\n"; rec.Body.String() != want {
		t.Errorf("body = %s, want %s", rec.Body, want)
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
	const (
		accounts = 40
		latency  = 50 * time.Millisecond
	)
	st := store.NewMemory()
	st.AddCustomer(domain.Customer{ID: "cus-many", Name: "Many Pockets"})
	for i := range accounts {
		st.AddAccount(domain.Account{
			ID: fmt.Sprintf("acc-%d", i), CustomerID: "cus-many",
			Balance: domain.Money{Amount: 100, Currency: domain.EUR},
			Status:  domain.StatusActive,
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
	var got customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if want := []domain.Money{{Amount: accounts * 100, Currency: domain.EUR}}; !reflect.DeepEqual(got.Balances, want) {
		t.Errorf("balances = %+v, want %+v", got.Balances, want)
	}
	// Sequential calls would take accounts*latency (2s); bounded concurrency
	// needs accounts/maxConcurrentLedgerCalls rounds (5 rounds, 250ms).
	if limit := accounts * latency / 2; elapsed >= limit {
		t.Errorf("summary took %v, want well under %v", elapsed, limit)
	}
}

func TestCustomerSummaryCancelled(t *testing.T) {
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	s := NewServer(st, ledger.NewClient(st, time.Hour, logger), logger)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/customers/summary?customer_id=cus-001", nil)
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}
