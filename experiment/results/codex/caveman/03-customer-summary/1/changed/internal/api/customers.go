package api

import (
	"context"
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
	balances, err := s.customerBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "ledger balance lookup failed", "customer-id", id, "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}
	s.log.InfoContext(ctx, "customer summary generated", "customer-id", id, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}

func (s *Server) customerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Bound ledger concurrency per request. Each worker writes to distinct slots.
	balances := make([]domain.Money, len(accounts))
	workers := min(16, len(accounts))
	var wg sync.WaitGroup
	for start := range workers {
		wg.Go(func() {
			for i := start; i < len(accounts) && ctx.Err() == nil; i += workers {
				balance, err := s.ledger.Balance(ctx, accounts[i].ID)
				if err != nil {
					cancel(err)
					return
				}
				balances[i] = balance
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	result := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		result = append(result, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	return result, nil
}
