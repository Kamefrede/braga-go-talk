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

// maxConcurrentLedgerCalls caps how many balance requests a single summary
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
	if err != nil {
		s.writeCustomerLookupError(w, r, customerID, err)
		return
	}
	// Every account counts, whatever its status: closed and hibernating
	// accounts still hold money the customer owns.
	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.writeCustomerLookupError(w, r, customerID, err)
		return
	}

	start := time.Now()
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		if ctx.Err() != nil {
			s.log.WarnContext(ctx, "customer summary abandoned by client",
				"customer-id", customer.ID, "account-count", len(accounts), "error", err)
		} else {
			s.log.ErrorContext(ctx, "fetching ledger balances failed",
				"customer-id", customer.ID, "account-count", len(accounts), "error", err)
		}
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
	for currency, amount := range totals {
		summary.Balances = append(summary.Balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(summary.Balances, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary computed",
		"customer-id", customer.ID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
		"ledger-duration-ms", time.Since(start).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) writeCustomerLookupError(w http.ResponseWriter, r *http.Request, customerID string, err error) {
	ctx := r.Context()
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxConcurrentLedgerCalls requests in flight. The result is in
// the same order as accounts. If any call fails, the remaining ones are
// cancelled and the first error is returned.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
	)
	fail := func(err error) {
		errOnce.Do(func() {
			firstErr = err
			cancel()
		})
	}

	balances := make([]domain.Money, len(accounts))
	slots := make(chan struct{}, maxConcurrentLedgerCalls)
	for i, account := range accounts {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				fail(ctx.Err())
				return
			}
			balance, err := s.ledger.Balance(ctx, account.ID)
			if err != nil {
				fail(err)
				return
			}
			balances[i] = balance
		})
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}
	return balances, nil
}
