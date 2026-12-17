package api

import (
	"cmp"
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
	Amounts    []domain.Money `json:"amounts"`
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
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type balanceResult struct {
		balance domain.Money
		err     error
	}
	results := make([]balanceResult, len(accounts))

	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balance, err := s.ledger.Balance(ctx, account.ID)
			results[i] = balanceResult{balance: balance, err: err}
		})
	}
	wg.Wait()

	totalsByCurrency := make(map[domain.Currency]int64)
	for i, account := range accounts {
		if err := results[i].err; err != nil {
			s.log.ErrorContext(ctx, "fetching balance for customer summary failed",
				"customer-id", customerID,
				"account-id", account.ID,
				"error", err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		balance := results[i].balance
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	totals := make([]domain.Money, 0, len(totalsByCurrency))
	for currency, amount := range totalsByCurrency {
		totals = append(totals, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(totals, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		ID:         customer.ID,
		CustomerID: customer.ID,
		Name:       customer.Name,
		Totals:     totals,
		Balances:   totals,
		Amounts:    totals,
	})
}
