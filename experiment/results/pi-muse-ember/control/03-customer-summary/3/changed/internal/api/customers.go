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
	ID         string         `json:"id"`
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Totals     []domain.Money `json:"totals"`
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
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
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
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "fetching customer summary balances from ledger",
		"customer-id", customerID, "account-count", len(accounts))

	// Fetch every balance concurrently: each ledger call is a slow network
	// round trip, so one goroutine per account avoids adding the latencies.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type balanceResult struct {
		accountID string
		balance   domain.Money
		err       error
	}
	results := make(chan balanceResult, len(accounts))
	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{accountID: accountID, balance: balance, err: err}
		}(account.ID)
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	totalsByCurrency := make(map[domain.Currency]int64)
	var fetchErr error
	var failedAccountID string
	for result := range results {
		if result.err != nil {
			if fetchErr == nil {
				fetchErr = result.err
				failedAccountID = result.accountID
				cancel()
			}
			continue
		}
		totalsByCurrency[result.balance.Currency] += result.balance.Amount
	}
	if fetchErr != nil {
		s.log.ErrorContext(ctx, "fetching account balance from ledger failed",
			"customer-id", customerID, "account-id", failedAccountID, "error", fetchErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totals := make([]domain.Money, 0, len(totalsByCurrency))
	for currency, amount := range totalsByCurrency {
		totals = append(totals, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(totals, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals))

	writeJSON(w, http.StatusOK, customerSummary{
		ID:         customer.ID,
		CustomerID: customer.ID,
		Name:       customer.Name,
		Totals:     totals,
		Balances:   totals,
	})
}
