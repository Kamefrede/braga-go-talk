package api

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Totals     []domain.Money `json:"totals"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balances[i], errs[i] = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		s.log.ErrorContext(ctx, "fetching balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary.Totals = append(summary.Totals, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary built", "customer-id", customerID, "account-count", len(accounts))
	writeJSON(w, http.StatusOK, summary)
}
