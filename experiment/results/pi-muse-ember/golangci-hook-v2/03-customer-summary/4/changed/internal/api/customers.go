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
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every ledger balance concurrently: each call is a slow
	// network round trip, so fetching them one after another would
	// multiply the latency by the number of accounts. Results and
	// errors are written to per-account slots, so no locking is needed.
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
		if err != nil {
			s.log.ErrorContext(ctx, "fetching account balance failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totals := make(map[domain.Currency]int64, len(balances))
	for _, balance := range balances {
		totals[balance.Currency] += balance.Amount
	}

	currencies := slices.Sorted(maps.Keys(totals))
	summed := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		summed = append(summed, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(summed),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   summed,
	})
}
