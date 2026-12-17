package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// maxConcurrentLedgerCalls caps how many balance lookups a single summary
// request keeps in flight, so a customer with many accounts cannot flood the
// ledger.
const maxConcurrentLedgerCalls = 8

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
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed",
			"customer-id", customerID, "account-count", len(accounts), "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
		return
	}

	totals, err := totalByCurrency(balances)
	if err != nil {
		s.log.ErrorContext(ctx, "totalling balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: totals})
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxConcurrentLedgerCalls in flight. The first failure cancels
// the remaining calls and is returned.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	balances := make([]domain.Money, len(accounts))
	sem := make(chan struct{}, maxConcurrentLedgerCalls)
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			balance, err := s.ledger.Balance(ctx, account.ID)
			if err != nil {
				cancel(err) // only the first cause is kept
				return
			}
			balances[i] = balance
		})
	}
	wg.Wait()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return balances, nil
}

// totalByCurrency sums amounts per currency, sorted by currency code. It
// never returns a nil slice, so an account-less customer encodes as [].
func totalByCurrency(amounts []domain.Money) ([]domain.Money, error) {
	sums := make(map[domain.Currency]int64)
	for _, m := range amounts {
		sum := sums[m.Currency]
		if (m.Amount > 0 && sum > math.MaxInt64-m.Amount) || (m.Amount < 0 && sum < math.MinInt64-m.Amount) {
			return nil, fmt.Errorf("total in %s overflows", m.Currency)
		}
		sums[m.Currency] = sum + m.Amount
	}

	totals := make([]domain.Money, 0, len(sums))
	for currency, amount := range sums {
		totals = append(totals, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(totals, func(a, b domain.Money) int { return cmp.Compare(a.Currency, b.Currency) })
	return totals, nil
}
