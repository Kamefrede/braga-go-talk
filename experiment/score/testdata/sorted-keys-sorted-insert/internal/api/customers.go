package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"grumblewick/internal/domain"
)

// maxLedgerCalls caps concurrent ledger round trips per request so one
// customer with many accounts cannot flood the ledger.
const maxLedgerCalls = 8

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Balances   []domain.Money `json:"balances"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances, err := s.fetchBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed", "customer-id", customerID, "account-count", len(accounts), "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
		return
	}

	totals := totalByCurrency(balances)
	s.log.InfoContext(ctx, "customer summary built", "customer-id", customerID, "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: totals})
}

// fetchBalances asks the ledger for every account's balance concurrently and
// returns them in account order. The first failure cancels the other calls.
func (s *Server) fetchBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	balances := make([]domain.Money, len(accounts))
	sem := make(chan struct{}, maxLedgerCalls)
	var wg sync.WaitGroup
	for i, a := range accounts {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := s.ledger.Balance(ctx, a.ID)
			if err != nil {
				cancel(err)
				return
			}
			balances[i] = b
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return balances, nil
}

// totalByCurrency sums balances per currency, sorted by currency code.
func totalByCurrency(balances []domain.Money) []domain.Money {
	totals := []domain.Money{}
	for _, b := range balances {
		i, found := slices.BinarySearchFunc(totals, b.Currency, func(m domain.Money, c domain.Currency) int {
			return strings.Compare(string(m.Currency), string(c))
		})
		if !found {
			totals = slices.Insert(totals, i, domain.Money{Currency: b.Currency})
		}
		totals[i].Amount += b.Amount
	}
	return totals
}
