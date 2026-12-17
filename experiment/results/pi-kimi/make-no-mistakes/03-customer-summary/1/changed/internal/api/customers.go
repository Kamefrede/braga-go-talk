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
	balance domain.Money
	err     error
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	ctx := r.Context()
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
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	ledgerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan balanceResult, len(accounts))
	for _, account := range accounts {
		go func() {
			balance, err := s.ledger.Balance(ledgerCtx, account.ID)
			results <- balanceResult{balance: balance, err: err}
		}()
	}

	totals := make(map[domain.Currency]int64)
	var balanceErr error
	for range accounts {
		result := <-results
		if result.err != nil {
			if balanceErr == nil {
				balanceErr = result.err
				cancel()
			}
			continue
		}
		totals[result.balance.Currency] += result.balance.Amount
	}
	if balanceErr != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances for customer summary failed", "customer-id", customerID, "error", balanceErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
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
