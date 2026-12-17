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
	CustomerID    string         `json:"customer_id"`
	Name          string         `json:"name"`
	Totals        []domain.Money `json:"totals"`
	Balances      []domain.Money `json:"balances"`
	TotalBalances []domain.Money `json:"total_balances"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		s.log.WarnContext(ctx, "customer summary requested without customer id")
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
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "fetching customer summary balances",
		"customer-id", customerID, "account-count", len(accounts))

	// Fetch every balance concurrently: each ledger call is a slow
	// network round trip, so awaiting them one after another would
	// sum the latencies. Each goroutine writes only its own slot,
	// so no locking is needed while collecting the results.
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balances[i], errs[i] = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	for i, err := range errs {
		if err == nil {
			continue
		}
		s.log.ErrorContext(ctx, "fetching ledger balance failed",
			"customer-id", customerID,
			"account-id", accounts[i].ID,
			"error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	totalsByCurrency := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	currencies := slices.Sorted(maps.Keys(totalsByCurrency))
	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{Amount: totalsByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary computed",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals))

	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID:    customer.ID,
		Name:          customer.Name,
		Totals:        totals,
		Balances:      totals,
		TotalBalances: totals,
	})
}
