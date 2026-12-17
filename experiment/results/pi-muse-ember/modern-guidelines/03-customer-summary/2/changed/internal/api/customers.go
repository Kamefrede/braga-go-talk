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
	CustomerID string         `json:"customer_id"`
	Name       string         `json:"name"`
	Totals     []domain.Money `json:"totals"`
	Balances   []domain.Money `json:"balances"`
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
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.DebugContext(ctx, "fetching customer account balances from ledger",
		"customer-id", customerID,
		"account-count", len(accounts),
	)

	// Each ledger call is a slow network round trip, so fetch all
	// balances concurrently instead of one after the other. Each
	// goroutine writes to its own index, so no locking is needed.
	type balanceResult struct {
		money domain.Money
		err   error
	}
	results := make([]balanceResult, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			money, err := s.ledger.Balance(ctx, account.ID)
			results[i] = balanceResult{money: money, err: err}
			if err != nil {
				s.log.ErrorContext(ctx, "ledger balance fetch failed",
					"customer-id", customerID,
					"account-id", account.ID,
					"error", err,
				)
			}
		})
	}
	wg.Wait()

	totalsByCurrency := make(map[domain.Currency]int64, len(accounts))
	for i, result := range results {
		if result.err != nil {
			s.log.ErrorContext(ctx, "customer summary failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", result.err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totalsByCurrency[result.money.Currency] += result.money.Amount
	}

	currencies := slices.Sorted(maps.Keys(totalsByCurrency))
	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{Amount: totalsByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary computed",
		slog.String("customer-id", customerID),
		slog.Int("account-count", len(accounts)),
		slog.Int("currency-count", len(totals)),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Totals:     totals,
		Balances:   totals,
	})
}
