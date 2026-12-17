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
		s.log.ErrorContext(ctx, "fetching customer balances failed", "customer-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.InfoContext(ctx, "customer summary generated", "customer-id", id, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}

func (s *Server) customerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Bound concurrent ledger requests even for customers with many accounts.
	slots := make(chan struct{}, 16)
	amounts := make([]domain.Money, len(accounts))
	var wg sync.WaitGroup
	for i, a := range accounts {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			balance, err := s.ledger.Balance(ctx, a.ID)
			if err != nil {
				cancel(err)
				return
			}
			amounts[i] = balance
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	totals := make(map[domain.Currency]int64)
	for _, m := range amounts {
		totals[m.Currency] += m.Amount
	}
	balances := make([]domain.Money, 0, len(totals))
	for _, c := range slices.Sorted(maps.Keys(totals)) {
		balances = append(balances, domain.Money{Currency: c, Amount: totals[c]})
	}
	return balances, nil
}
