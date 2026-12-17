package api

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// customerSummary is the response for handleCustomerSummary.
// ID and CustomerID carry the same value, as do Balances and Totals,
// so clients can use either naming.
type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Balances   []domain.Money `json:"balances"`
	Totals     []domain.Money `json:"totals"`
}

// handleCustomerSummary reports a customer's total balance per currency.
func (s *Server) handleCustomerSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		s.log.WarnContext(ctx, "customer summary requested without customer_id")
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
		s.log.ErrorContext(ctx, "customer summary failed", "customer-id", customerID, "error", err)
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
		s.log.ErrorContext(ctx, "customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every balance concurrently: each ledger call is a slow
	// network round trip. Results are written to per-index slots, so
	// no locking is needed.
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
			s.log.ErrorContext(ctx, "fetching ledger balance failed",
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

	sortedBalances := make([]domain.Money, 0, len(totals))
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		sortedBalances = append(sortedBalances, domain.Money{
			Amount:   totals[currency],
			Currency: currency,
		})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(sortedBalances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		ID:         customer.ID,
		Name:       customer.Name,
		Balances:   sortedBalances,
		Totals:     sortedBalances,
	})
}
