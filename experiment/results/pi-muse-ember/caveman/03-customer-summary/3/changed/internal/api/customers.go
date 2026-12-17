package api

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Totals     []domain.Money `json:"totals"`
	Balances   []domain.Money `json:"balances"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "fetching customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every balance from the ledger concurrently: each call is a
	// separate slow round trip, so sequential calls would sum the latencies.
	start := time.Now()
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

	for i, err := range errs {
		if err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totalsByCurrency := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	currencies := make([]domain.Currency, 0, len(totalsByCurrency))
	for currency := range totalsByCurrency {
		currencies = append(currencies, currency)
	}
	slices.Sort(currencies)

	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{Amount: totalsByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals),
		slog.Duration("duration", time.Since(start)),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		ID:         customer.ID,
		Name:       customer.Name,
		Totals:     totals,
		Balances:   totals,
	})
}
