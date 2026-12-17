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
	balances, err := s.customerBalances(ctx, accounts)
	if err != nil {
		log.ErrorContext(ctx, "fetching ledger balances failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "ledger unavailable")
		return
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}

func (s *Server) customerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Limit concurrent ledger calls per request, even for large customers.
	const maxWorkers = 16
	jobs := make(chan string)
	totals := make(map[domain.Currency]int64)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(maxWorkers, len(accounts)) {
		wg.Go(func() {
			for id := range jobs {
				balance, err := s.ledger.Balance(ctx, id)
				if err != nil {
					cancel(err)
					return
				}
				mu.Lock()
				totals[balance.Currency] += balance.Amount
				mu.Unlock()
			}
		})
	}
dispatch:
	for _, account := range accounts {
		select {
		case jobs <- account.ID:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	balances := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		balances = append(balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	return balances, nil
}
