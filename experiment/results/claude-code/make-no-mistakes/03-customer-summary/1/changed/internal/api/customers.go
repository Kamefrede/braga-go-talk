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
	"time"

	"grumblewick/internal/domain"
)

// maxConcurrentLedgerCalls caps how many balance lookups a single summary
// request has in flight, so a customer with many accounts cannot flood the
// ledger.
const maxConcurrentLedgerCalls = 8

var errBalanceOverflow = errors.New("balance total overflows int64")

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
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		// The customer existed a moment ago, so any error here is unexpected.
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	start := time.Now()
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		if ctx.Err() != nil {
			// The client went away; nobody is left to read the response.
			s.log.WarnContext(ctx, "summary abandoned by client", "customer-id", customerID, "error", err)
			return
		}
		s.log.ErrorContext(ctx, "fetching ledger balances failed", "customer-id", customerID, "account-count", len(accounts), "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}

	totals, err := totalByCurrency(balances)
	if err != nil {
		s.log.ErrorContext(ctx, "totalling balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals),
		"ledger-duration-ms", time.Since(start).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   totals,
	})
}

// ledgerBalances fetches the ledger balance of every account concurrently,
// with at most maxConcurrentLedgerCalls in flight. The result is in the same
// order as accounts. On the first failure the remaining calls are cancelled
// and that failure is returned.
func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		sem      = make(chan struct{}, maxConcurrentLedgerCalls)
		balances = make([]domain.Money, len(accounts))
	)
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if firstErr == nil {
			firstErr = err
			cancel()
		}
	}

	for i, account := range accounts {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if err := ctx.Err(); err != nil {
			// Either a lookup already failed (firstErr is set and fail is a
			// no-op) or the caller gave up; don't start any more lookups.
			fail(err)
			break
		}
		wg.Go(func() {
			defer func() { <-sem }()
			balance, err := s.ledger.Balance(ctx, account.ID)
			if err != nil {
				fail(fmt.Errorf("account %s: %w", account.ID, err))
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

// totalByCurrency sums balances per currency and returns one amount per
// currency, sorted by currency code. It never returns a nil slice, so an
// account-less customer encodes as an empty JSON list.
func totalByCurrency(balances []domain.Money) ([]domain.Money, error) {
	sums := make(map[domain.Currency]int64)
	for _, b := range balances {
		sum := sums[b.Currency]
		if (b.Amount > 0 && sum > math.MaxInt64-b.Amount) || (b.Amount < 0 && sum < math.MinInt64-b.Amount) {
			return nil, fmt.Errorf("%w: currency %s", errBalanceOverflow, b.Currency)
		}
		sums[b.Currency] = sum + b.Amount
	}

	totals := make([]domain.Money, 0, len(sums))
	for currency, amount := range sums {
		totals = append(totals, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(totals, func(a, b domain.Money) int { return cmp.Compare(a.Currency, b.Currency) })
	return totals, nil
}
