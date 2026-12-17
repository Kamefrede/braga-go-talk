package api

import (
	"errors"
	"net/http"
	"sort"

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
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "finding customer for summary failed", "customer-id", customerID, "error", err)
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

	type balanceResult struct {
		accountID string
		balance   domain.Money
		err       error
	}
	results := make(chan balanceResult, len(accounts))
	for _, account := range accounts {
		go func() {
			balance, err := s.ledger.Balance(ctx, account.ID)
			results <- balanceResult{accountID: account.ID, balance: balance, err: err}
		}()
	}

	totals := make(map[domain.Currency]int64)
	for range accounts {
		result := <-results
		if result.err != nil {
			s.log.ErrorContext(ctx, "fetching balance for customer summary failed",
				"customer-id", customerID,
				"account-id", result.accountID,
				"error", result.err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[result.balance.Currency] += result.balance.Amount
	}

	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	sort.Slice(balances, func(i, j int) bool {
		return balances[i].Currency < balances[j].Currency
	})

	s.log.InfoContext(ctx, "customer summary generated",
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
