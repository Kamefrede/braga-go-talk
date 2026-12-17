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
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type balanceResult struct {
		index   int
		balance domain.Money
		err     error
	}
	results := make(chan balanceResult, len(accounts))
	for i, account := range accounts {
		go func(index int, accountID string) {
			balance, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{index: index, balance: balance, err: err}
		}(i, account.ID)
	}

	balances := make([]domain.Money, len(accounts))
	var balanceErr error
	for range accounts {
		result := <-results
		if result.err != nil {
			if balanceErr == nil {
				balanceErr = result.err
			}
			continue
		}
		balances[result.index] = result.balance
	}
	if balanceErr != nil {
		s.log.ErrorContext(ctx, "fetching customer balances failed", "customer-id", customerID, "error", balanceErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	summaryBalances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		summaryBalances = append(summaryBalances, domain.Money{Amount: amount, Currency: currency})
	}
	sort.Slice(summaryBalances, func(i, j int) bool {
		return summaryBalances[i].Currency < summaryBalances[j].Currency
	})

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summaryBalances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   summaryBalances,
	})
}
