package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Balances   []domain.Money `json:"balances"`
}

type balanceResult struct {
	accountID string
	balance   domain.Money
	err       error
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
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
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

	// Each ledger call is a network round trip, so fetch balances
	// concurrently and collect results over a channel. Aggregation
	// happens only in this goroutine, after collection.
	results := make(chan balanceResult, len(accounts))
	for _, account := range accounts {
		go func(accountID string) {
			balance, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{accountID: accountID, balance: balance, err: err}
		}(account.ID)
	}

	totals := make(map[domain.Currency]int64)
	for range accounts {
		result := <-results
		if result.err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance failed",
				"customer-id", customerID, "account-id", result.accountID, "error", result.err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[result.balance.Currency] += result.balance.Amount
	}

	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(balances, func(a, b domain.Money) int {
		return cmp.Compare(string(a.Currency), string(b.Currency))
	})

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
