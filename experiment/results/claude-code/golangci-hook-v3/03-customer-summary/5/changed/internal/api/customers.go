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

// maxConcurrentLedgerCalls caps how many balance lookups one request keeps
// in flight, so a customer with hundreds of accounts cannot flood the ledger.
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

	start := time.Now()
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed",
			"customer-id", customerID,
			"account-count", len(accounts),
			"error", err,
		)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}
	s.log.DebugContext(ctx, "ledger balances fetched",
		"customer-id", customerID,
		"account-count", len(accounts),
		"duration-ms", time.Since(start).Milliseconds(),
	)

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

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
	)
	writeJSON(w, http.StatusOK, summary)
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
