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

	// Bound concurrent ledger requests even for customers with many accounts.
	slots := make(chan struct{}, 16)
	results := make([]struct {
		balance domain.Money
		err     error
	}, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			results[i].balance, results[i].err = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64)
	for i, result := range results {
		if result.err != nil {
			log.ErrorContext(ctx, "ledger balance failed", "account-id", accounts[i].ID, "error", result.err)
			writeError(w, http.StatusBadGateway, "ledger unavailable")
			return
		}
		totals[result.balance.Currency] += result.balance.Amount
	}
	balances := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		balances = append(balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: balances})
}
