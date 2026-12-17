package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string         `json:"customer_id"`
	ID         string         `json:"id"`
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
	if err != nil {
		// Customer was found above, so this is not ErrCustomerNotFound in
		// practice, but handle it the same way for safety.
		if errors.Is(err, domain.ErrCustomerNotFound) {
			s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
			writeError(w, http.StatusNotFound, "customer not found")
			return
		}
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every balance from the ledger concurrently: each call is a
	// slow network round trip, so doing them one after another would
	// needlessly delay the response when a customer has many accounts.
	// Each goroutine writes only to its own slice slot, so no locking is
	// needed and the race detector stays happy.
	type result struct {
		money domain.Money
		err   error
	}
	results := make([]result, len(accounts))
	var wg sync.WaitGroup
	for i, acc := range accounts {
		wg.Add(1)
		go func(slot int, accountID string) {
			defer wg.Done()
			money, err := s.ledger.Balance(ctx, accountID)
			results[slot] = result{money: money, err: err}
		}(i, acc.ID)
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64)
	for i, res := range results {
		if res.err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", res.err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[res.money.Currency] += res.money.Amount
	}

	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(balances, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary computed",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		ID:         customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
