package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// maxConcurrentLedgerCalls caps how many balance lookups one summary request
// keeps in flight, so a customer with many accounts cannot flood the ledger.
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
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	start := time.Now()
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		if ctx.Err() != nil {
			// The client went away; nobody is left to read a response.
			s.log.WarnContext(ctx, "customer summary abandoned", "customer-id", customerID, "error", err)
			return
		}
		s.log.ErrorContext(ctx, "fetching ledger balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
		return
	}

	summary := customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   totalsByCurrency(balances),
	}
	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
		"ledger-duration-ms", time.Since(start).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, summary)
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// returning them in the same order as accounts. The first failure cancels
// the lookups still in flight and is the error returned.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	balances := make([]domain.Money, len(accounts))
	failed := make([]bool, len(accounts))
	sem := make(chan struct{}, maxConcurrentLedgerCalls)
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				failed[i] = true
				return
			}
			balance, err := s.ledger.Balance(ctx, account.ID)
			if err != nil {
				failed[i] = true
				cancel(err) // only the first cause sticks
				return
			}
			balances[i] = balance
		})
	}
	wg.Wait()

	if slices.Contains(failed, true) {
		// The cause is the first ledger error, or the request's own
		// cancellation if that came first.
		return nil, context.Cause(ctx)
	}
	return balances, nil
}

// totalsByCurrency sums balances per currency, sorted by currency code. It
// never returns nil, so a customer without accounts gets an empty list.
func totalsByCurrency(balances []domain.Money) []domain.Money {
	sums := make(map[domain.Currency]int64)
	for _, b := range balances {
		sums[b.Currency] += b.Amount
	}
	totals := make([]domain.Money, 0, len(sums))
	for currency, amount := range sums {
		totals = append(totals, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(totals, func(a, b domain.Money) int { return cmp.Compare(a.Currency, b.Currency) })
	return totals
}
