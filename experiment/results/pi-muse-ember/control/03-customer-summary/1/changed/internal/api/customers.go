package api

import (
	"errors"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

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
		s.log.ErrorContext(ctx, "customer summary: fetching customer failed", "customer-id", customerID, "error", err)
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
		s.log.ErrorContext(ctx, "customer summary: listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "customer summary requested", "customer-id", customerID, "account-count", len(accounts))

	// Fetch balances concurrently: each ledger call is a slow network
	// round trip, so waiting for them one after another would add up.
	type balanceResult struct {
		accountID string
		money     domain.Money
		err       error
	}
	results := make(chan balanceResult, len(accounts))
	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(accountID string) {
			defer wg.Done()
			money, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{accountID: accountID, money: money, err: err}
		}(account.ID)
	}
	wg.Wait()
	close(results)

	totals := make(map[domain.Currency]int64)
	var fetchErr error
	var failedAccount string
	for result := range results {
		if result.err != nil {
			if fetchErr == nil {
				fetchErr = result.err
				failedAccount = result.accountID
			}
			continue
		}
		totals[result.money.Currency] += result.money.Amount
	}
	if fetchErr != nil {
		s.log.ErrorContext(ctx, "customer summary: fetching ledger balance failed",
			"customer-id", customerID, "account-id", failedAccount, "error", fetchErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	currencies := make([]domain.Currency, 0, len(totals))
	for currency := range totals {
		currencies = append(currencies, currency)
	}
	slices.Sort(currencies)

	balances := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		balances = append(balances, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(balances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
