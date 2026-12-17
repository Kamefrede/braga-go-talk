package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// maxConcurrentLedgerCalls bounds how many balance requests a single summary
// keeps in flight, so a customer with many accounts can't flood the ledger.
const maxConcurrentLedgerCalls = 8

type customerSummary struct {
	CustomerID string `json:"customer_id"`
	Name       string `json:"name"`
	// Balances holds one total per currency, sorted by currency code.
	Balances []domain.Money `json:"balances"`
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

	start := time.Now()
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		if ctx.Err() != nil {
			s.log.WarnContext(ctx, "summary abandoned by client", "customer-id", customerID, "error", err)
		} else {
			s.log.ErrorContext(ctx, "fetching ledger balances failed",
				"customer-id", customerID, "account-count", len(accounts), "error", err)
		}
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, b := range balances {
		totals[b.Currency] += b.Amount
	}
	summary := customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   make([]domain.Money, 0, len(totals)),
	}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary.Balances = append(summary.Balances, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
		"ledger-ms", time.Since(start).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, summary)
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxConcurrentLedgerCalls requests in flight. The result is in
// the same order as accounts. The first failure cancels the remaining calls.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	balances := make([]domain.Money, len(accounts))
	slots := make(chan struct{}, maxConcurrentLedgerCalls)
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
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

	// Non-nil if a call failed or the caller's context ended, in which case
	// some balances may be missing.
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return balances, nil
}
