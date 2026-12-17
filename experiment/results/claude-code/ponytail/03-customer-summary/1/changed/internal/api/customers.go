package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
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
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every balance concurrently; the first failure cancels the rest.
	// shortcut: one goroutine per account with no cap, add a limit if customers reach hundreds of accounts.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, a := range accounts {
		wg.Go(func() {
			balances[i], errs[i] = s.ledger.Balance(ctx, a.ID)
			if errs[i] != nil {
				cancel()
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}

	totals := map[domain.Currency]int64{}
	for _, b := range balances {
		totals[b.Currency] += b.Amount
	}
	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: []domain.Money{}}
	for c, amount := range totals {
		summary.Balances = append(summary.Balances, domain.Money{Amount: amount, Currency: c})
	}
	slices.SortFunc(summary.Balances, func(a, b domain.Money) int { return strings.Compare(string(a.Currency), string(b.Currency)) })

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(summary.Balances))
	writeJSON(w, http.StatusOK, summary)
}
