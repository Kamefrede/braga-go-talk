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

	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balances[i], errs[i] = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64)
	for i, balance := range balances {
		if errs[i] != nil {
			log.ErrorContext(ctx, "ledger balance lookup failed", "account-id", accounts[i].ID, "error", errs[i])
			writeError(w, http.StatusBadGateway, "ledger balance unavailable")
			return
		}
		totals[balance.Currency] += balance.Amount
	}
	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: make([]domain.Money, 0, len(totals))}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary.Balances = append(summary.Balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, summary)
}
