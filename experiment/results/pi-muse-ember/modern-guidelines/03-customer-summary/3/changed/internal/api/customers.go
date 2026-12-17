package api

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID    string         `json:"customer_id"`
	ID            string         `json:"id"`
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
		s.log.ErrorContext(ctx, "customer summary lookup failed", "customer-id", customerID, "error", err)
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
		s.log.ErrorContext(ctx, "customer summary failed to list accounts", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every account's balance from the ledger concurrently: each call
	// is a separate network round trip, so doing them one after another
	// would multiply the latency by the number of accounts. Each goroutine
	// writes only its own index, so no locking is needed.
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i := range accounts {
		wg.Go(func() {
			balance, err := s.ledger.Balance(ctx, accounts[i].ID)
			balances[i] = balance
			errs[i] = err
			if err != nil {
				s.log.ErrorContext(ctx, "ledger balance fetch failed",
					"customer-id", customerID,
					"account-id", accounts[i].ID,
					"error", err,
				)
			}
		})
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		s.log.ErrorContext(ctx, "customer summary failed to fetch balances", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	amountByCurrency := make(map[domain.Currency]int64, len(balances))
	for _, balance := range balances {
		amountByCurrency[balance.Currency] += balance.Amount
	}

	totals := make([]domain.Money, 0, len(amountByCurrency))
	for _, currency := range slices.Sorted(maps.Keys(amountByCurrency)) {
		totals = append(totals, domain.Money{Amount: amountByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		slog.Int("account-count", len(accounts)),
		slog.Int("currency-count", len(totals)),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID:    customer.ID,
		ID:            customer.ID,
		Name:          customer.Name,
		Totals:        totals,
		Balances:      totals,
		TotalBalances: totals,
	})
}
