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

	balances, err := s.fetchAccountBalances(ctx, accounts)
	if err != nil {
		s.log.ErrorContext(ctx, "fetching account balances failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totalsByCurrency := make(map[domain.Currency]int64, len(balances))
	for _, balance := range balances {
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	currencies := slices.Sorted(maps.Keys(totalsByCurrency))
	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{
			Amount:   totalsByCurrency[currency],
			Currency: currency,
		})
	}

	s.log.InfoContext(ctx, "customer summary built",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   totals,
	})
}

func (s *Server) fetchAccountBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))

	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balance, err := s.ledger.Balance(ctx, account.ID)
			if err != nil {
				errs[i] = err
				cancel()
				return
			}
			balances[i] = balance
		})
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return balances, nil
}
