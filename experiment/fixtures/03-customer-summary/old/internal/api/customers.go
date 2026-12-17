package api

import (
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"sync"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Totals     []domain.Money `json:"totals"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		slog.Warn("summary requested for unknown customer", "customerID", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.Error("listing accounts failed", "customer_id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Add(1)
		go func(i int, accountID string) {
			defer wg.Done()
			balances[i], errs[i] = s.ledger.Balance(ctx, accountID)
		}(i, account.ID)
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		s.log.Error("fetching balances failed", "customer_id", customerID, "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}

	totals := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}
	currencies := make([]domain.Currency, 0, len(totals))
	for currency := range totals {
		currencies = append(currencies, currency)
	}
	sort.Slice(currencies, func(i, j int) bool { return currencies[i] < currencies[j] })

	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name}
	for _, currency := range currencies {
		summary.Totals = append(summary.Totals, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.Info("customer summary built", "customer_id", customerID, "accountCount", len(accounts))
	writeJSON(w, http.StatusOK, summary)
}
