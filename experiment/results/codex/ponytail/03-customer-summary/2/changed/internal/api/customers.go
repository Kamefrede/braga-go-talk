package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Balances   []domain.Money `json:"balances"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("customer_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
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

	type result struct {
		balance domain.Money
		err     error
	}
	results := make(chan result, len(accounts))
	for _, account := range accounts {
		go func() {
			balance, err := s.ledger.Balance(ctx, account.ID)
			results <- result{balance, err}
		}()
	}

	totals := make(map[domain.Currency]int64)
	for range accounts {
		res := <-results
		if res.err != nil {
			log.ErrorContext(ctx, "ledger balance lookup failed", "error", res.err)
			writeError(w, http.StatusBadGateway, "ledger unavailable")
			return
		}
		balance := res.balance
		totals[balance.Currency] += balance.Amount
	}

	balances := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		balances = append(balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}
