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
	log := s.log.With("customer-id", id)
	customer, err := s.store.Customer(id)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		log.WarnContext(ctx, "summary requested for unknown customer")
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		log.ErrorContext(ctx, "customer lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	accounts, err := s.store.AccountsByCustomer(id)
	if err != nil {
		log.ErrorContext(ctx, "listing accounts failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances, err := s.accountBalances(ctx, accounts)
	if err != nil {
		log.ErrorContext(ctx, "ledger balance lookup failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
		return
	}
	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	amounts := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		amounts = append(amounts, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(amounts))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: amounts})
}

func (s *Server) accountBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Limit in-flight ledger requests per summary. Each worker owns a distinct result slot.
	const maxConcurrent = 16
	slots := make(chan struct{}, maxConcurrent)
	balances := make([]domain.Money, len(accounts))
	var wg sync.WaitGroup
	for i := range accounts {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			balance, err := s.ledger.Balance(ctx, accounts[i].ID)
			if err != nil {
				cancel(err)
				return
			}
			balances[i] = balance
		})
	}
	wg.Wait()
	return balances, context.Cause(ctx)
}
