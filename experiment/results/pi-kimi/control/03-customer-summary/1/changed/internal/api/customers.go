package api

import (
	"context"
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
		s.log.ErrorContext(ctx, "loading customer for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Ledger calls are independent network round trips. Keep each result in its
	// account's slot so aggregation remains deterministic without shared writes.
	ledgerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	balances := make([]domain.Money, len(accounts))
	balanceErrs := make([]error, len(accounts))
	var wg sync.WaitGroup
	wg.Add(len(accounts))
	for i, account := range accounts {
		go func() {
			defer wg.Done()
			balances[i], balanceErrs[i] = s.ledger.Balance(ledgerCtx, account.ID)
			if balanceErrs[i] != nil {
				cancel()
			}
		}()
	}
	wg.Wait()

	for _, err := range balanceErrs {
		if err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balances for summary failed", "customer-id", customerID, "error", err)
			writeError(w, http.StatusBadGateway, "ledger unavailable")
			return
		}
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	summary := customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   make([]domain.Money, 0, len(totals)),
	}
	for currency, amount := range totals {
		summary.Balances = append(summary.Balances, domain.Money{Amount: amount, Currency: currency})
	}
	sort.Slice(summary.Balances, func(i, j int) bool {
		return summary.Balances[i].Currency < summary.Balances[j].Currency
	})

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summary.Balances),
	)
	writeJSON(w, http.StatusOK, summary)
}
