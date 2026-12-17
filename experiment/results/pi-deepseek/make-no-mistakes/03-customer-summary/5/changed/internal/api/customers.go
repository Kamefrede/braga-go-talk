package api

import (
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
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances := make([]domain.Money, len(accounts))
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error
	for i, account := range accounts {
		wg.Add(1)
		go func(index int, accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(ctx, accountID)
			if err != nil {
				errOnce.Do(func() { firstErr = err })
				s.log.ErrorContext(ctx, "fetching ledger balance failed",
					"customer-id", customerID,
					"account-id", accountID,
					"error", err,
				)
				return
			}
			balances[index] = balance
		}(i, account.ID)
	}
	wg.Wait()

	if firstErr != nil {
		s.log.ErrorContext(ctx, "customer summary failed", "customer-id", customerID, "error", firstErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}

	currencies := make([]domain.Currency, 0, len(totals))
	for currency := range totals {
		currencies = append(currencies, currency)
	}
	sort.Slice(currencies, func(i, j int) bool {
		return currencies[i] < currencies[j]
	})

	amounts := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		amounts = append(amounts, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(amounts),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   amounts,
	})
}
