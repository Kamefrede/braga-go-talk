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

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Balances   []domain.Money `json:"balances"`
}

type balanceResult struct {
	accountID string
	money     domain.Money
	err       error
}

// handleCustomerSummary reports a customer's total balance per currency.
// Balances are fetched from the ledger concurrently (each call is a slow
// network round trip) and aggregated by currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		s.log.WarnContext(ctx, "customer summary requested without customer_id")
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "looking up customer for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "customer summary started", "customer-id", customerID, "account-count", len(accounts))

	// Fetch balances concurrently: each ledger call is a slow round trip.
	// Results are sent over a buffered channel so goroutines never block
	// on send, and aggregation happens only in this goroutine after the
	// channel is drained, avoiding any shared mutable state / races.
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make(chan balanceResult, len(accounts))
	var wg sync.WaitGroup
	for _, acct := range accounts {
		wg.Add(1)
		go func(acct domain.Account) {
			defer wg.Done()
			money, err := s.ledger.Balance(fetchCtx, acct.ID)
			results <- balanceResult{accountID: acct.ID, money: money, err: err}
		}(acct)
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	// Aggregate in a single goroutine; no mutex needed.
	totals := make(map[domain.Currency]int64)
	var fetchErr error
	var fetchErrAccount string
	for res := range results {
		if res.err != nil {
			if fetchErr == nil {
				fetchErr = res.err
				fetchErrAccount = res.accountID
				cancel()
			}
			continue
		}
		totals[res.money.Currency] += res.money.Amount
	}
	if fetchErr != nil {
		s.log.ErrorContext(ctx, "fetching balance from ledger failed",
			"customer-id", customerID, "account-id", fetchErrAccount, "error", fetchErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(balances, func(a, b domain.Money) int {
		return cmp.Compare(string(a.Currency), string(b.Currency))
	})

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(balances),
		"balances", balances,
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		ID:         customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
