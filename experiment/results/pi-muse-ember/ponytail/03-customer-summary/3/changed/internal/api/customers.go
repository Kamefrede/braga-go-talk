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
	Totals     []domain.Money `json:"totals"`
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
		s.log.ErrorContext(ctx, "getting customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Each ledger call is a slow round trip, so fetch them concurrently.
	// Results are indexed by account position, so no locking is needed.
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, acc := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			balances[i], errs[i] = s.ledger.Balance(ctx, acc.ID)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance failed", "customer-id", customerID, "account-id", accounts[i].ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totals := make(map[domain.Currency]int64)
	for _, b := range balances {
		totals[b.Currency] += b.Amount
	}
	currencies := make([]domain.Currency, 0, len(totals))
	for c := range totals {
		currencies = append(currencies, c)
	}
	slices.Sort(currencies)

	summary := customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Totals:     make([]domain.Money, 0, len(currencies)),
	}
	for _, c := range currencies {
		summary.Totals = append(summary.Totals, domain.Money{Amount: totals[c], Currency: c})
	}

	s.log.InfoContext(ctx, "customer summary served", "customer-id", customerID, "account-count", len(accounts), "currency-count", len(currencies))
	writeJSON(w, http.StatusOK, summary)
}
