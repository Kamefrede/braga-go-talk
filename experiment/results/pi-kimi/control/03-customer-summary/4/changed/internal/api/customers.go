package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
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
		s.log.ErrorContext(ctx, "finding customer for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.DebugContext(ctx, "fetching balances for customer summary", "customer-id", customerID, "account-count", len(accounts))
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]domain.Money, len(accounts))
	var wg sync.WaitGroup
	var failOnce sync.Once
	var firstErr error
	var failedAccountID string

	for i, account := range accounts {
		wg.Add(1)
		go func(i int, accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(fetchCtx, accountID)
			results[i] = balance
			if err != nil {
				failOnce.Do(func() {
					firstErr = err
					failedAccountID = accountID
					cancel()
				})
			}
		}(i, account.ID)
	}
	wg.Wait()

	if firstErr != nil {
		s.log.ErrorContext(ctx, "fetching balance for customer summary failed",
			"customer-id", customerID, "account-id", failedAccountID, "error", firstErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range results {
		totals[balance.Currency] += balance.Amount
	}
	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	sort.Slice(balances, func(i, j int) bool {
		return balances[i].Currency < balances[j].Currency
	})

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
