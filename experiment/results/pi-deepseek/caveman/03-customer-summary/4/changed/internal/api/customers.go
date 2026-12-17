package api

import (
	"context"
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

type balanceResult struct {
	money domain.Money
	err   error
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

	balances := make([]domain.Money, 0, len(accounts))
	if len(accounts) > 0 {
		fetchCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		results := make(chan balanceResult, len(accounts))
		for _, account := range accounts {
			go func(accountID string) {
				balance, err := s.ledger.Balance(fetchCtx, accountID)
				if err != nil {
					cancel()
				}
				results <- balanceResult{money: balance, err: err}
			}(account.ID)
		}
		for range accounts {
			result := <-results
			if result.err != nil {
				err = result.err
				continue
			}
			balances = append(balances, result.money)
		}
		if err != nil {
			s.log.ErrorContext(ctx, "fetching balances failed", "customer-id", customerID, "account-count", len(accounts), "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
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
	summaryBalances := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		summaryBalances = append(summaryBalances, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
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
