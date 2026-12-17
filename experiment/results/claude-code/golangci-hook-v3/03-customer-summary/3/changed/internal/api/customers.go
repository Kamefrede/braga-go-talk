package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// maxLedgerCalls caps the ledger round trips a single summary request has
// in flight at once, so a customer with many accounts cannot flood the
// ledger.
const maxLedgerCalls = 8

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

	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed",
			"customer-id", customerID, "account-count", len(accounts), "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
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
	for _, c := range slices.Sorted(maps.Keys(totals)) {
		summary.Balances = append(summary.Balances, domain.Money{Amount: totals[c], Currency: c})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, summary)
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxLedgerCalls requests in flight. The first failure cancels
// the outstanding calls and is returned.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	balances := make([]domain.Money, len(accounts))
	sem := make(chan struct{}, maxLedgerCalls)
	var wg sync.WaitGroup
	for i, a := range accounts {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			b, err := s.ledger.Balance(ctx, a.ID)
			if err != nil {
				cancel(err)
				return
			}
			balances[i] = b
		})
	}
	wg.Wait()

	// The cause is the first ledger error, or the request's own
	// cancellation if the client went away.
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return balances, nil
}
