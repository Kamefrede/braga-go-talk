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

	type result struct {
		balance domain.Money
		err     error
	}
	results := make([]result, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			results[i].balance, results[i].err = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64)
	for i, res := range results {
		if res.err != nil {
			s.log.ErrorContext(ctx, "ledger balance lookup failed", "customer-id", id, "account-id", accounts[i].ID, "error", res.err)
			writeError(w, http.StatusBadGateway, "ledger unavailable")
			return
		}
		totals[res.balance.Currency] += res.balance.Amount
	}
	balances := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		balances = append(balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	s.log.InfoContext(ctx, "customer summary generated", "customer-id", id, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}
