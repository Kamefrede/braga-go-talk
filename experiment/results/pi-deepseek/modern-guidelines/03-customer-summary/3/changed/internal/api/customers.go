package api

import (
	"cmp"
	"context"
	"errors"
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
	if err != nil {
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every account balance from the ledger concurrently; each call is
	// an independent network round trip.
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			balance, err := s.ledger.Balance(fetchCtx, account.ID)
			if err != nil {
				errs[i] = err
				cancel()
				return
			}
			balances[i] = balance
		}()
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances failed",
			"customer-id", customerID,
			"account-count", len(accounts),
			"error", err,
		)
		writeError(w, http.StatusInternalServerError, "internal error")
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
	slices.SortFunc(currencies, func(a, b domain.Currency) int {
		return cmp.Compare(a, b)
	})

	summaryBalances := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		summaryBalances = append(summaryBalances, domain.Money{
			Amount:   totals[currency],
			Currency: currency,
		})
	}

	s.log.InfoContext(ctx, "customer summary computed",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summaryBalances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   summaryBalances,
	})
}
