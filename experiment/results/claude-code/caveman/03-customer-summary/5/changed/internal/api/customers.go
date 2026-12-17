package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// maxConcurrentLedgerCalls caps how many balance lookups a single request
// has in flight at once, so a customer with many accounts cannot flood the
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
		if ctx.Err() != nil {
			s.log.WarnContext(ctx, "summary abandoned by client", "customer-id", customerID, "error", err)
			return
		}
		s.log.ErrorContext(ctx, "fetching ledger balances failed", "customer-id", customerID, "error", err)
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
	for currency, amount := range totals {
		summary.Balances = append(summary.Balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(summary.Balances, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
	)
	writeJSON(w, http.StatusOK, summary)
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxConcurrentLedgerCalls in flight. The result is in the same
// order as accounts. The first failure cancels the remaining lookups.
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
