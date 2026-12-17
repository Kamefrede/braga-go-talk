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
	Balances   []domain.Money `json:"balances"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.URL.Query().Get("customer_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}
	customer, err := s.store.Customer(id)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", id)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "customer lookup failed", "customer-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	accounts, err := s.store.AccountsByCustomer(id)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	const maxConcurrent = 16
	slots := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	for i, account := range accounts {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			balances[i], errs[i] = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64)
	for i, balance := range balances {
		if errs[i] != nil {
			s.log.ErrorContext(ctx, "ledger balance failed", "customer-id", id, "account-id", accounts[i].ID, "error", errs[i])
			writeError(w, http.StatusBadGateway, "ledger unavailable")
			return
		}
		totals[balance.Currency] += balance.Amount
	}
	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: make([]domain.Money, 0, len(totals))}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary.Balances = append(summary.Balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	s.log.InfoContext(ctx, "customer summary generated", "customer-id", id, "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, summary)
}
