package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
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
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	customer, err := s.store.Customer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "loading customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch all balances concurrently: each ledger call is a network round trip.
	type balanceResult struct {
		money domain.Money
		err   error
	}
	results := make([]balanceResult, len(accounts))
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			balance, err := s.ledger.Balance(fetchCtx, account.ID)
			if err != nil {
				cancel()
			}
			results[i] = balanceResult{money: balance, err: err}
		}()
	}
	wg.Wait()

	for _, result := range results {
		if result.err != nil {
			s.log.ErrorContext(ctx, "fetching account balance failed",
				"customer-id", customerID,
				"error", result.err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totalsByCurrency := make(map[domain.Currency]int64)
	for _, result := range results {
		m := result.money
		totalsByCurrency[m.Currency] += m.Amount
	}

	currencies := make([]domain.Currency, 0, len(totalsByCurrency))
	for currency := range totalsByCurrency {
		currencies = append(currencies, currency)
	}
	sort.Slice(currencies, func(i, j int) bool {
		return currencies[i] < currencies[j]
	})

	balances := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		balances = append(balances, domain.Money{
			Amount:   totalsByCurrency[currency],
			Currency: currency,
		})
	}

	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(balances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
