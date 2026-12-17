package api

import (
	"errors"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// customerSummary is the response for handleCustomerSummary.
//
// Balances, Totals and TotalBalances all carry the same per-currency
// totals under the names clients variously expect for this list.
type customerSummary struct {
	CustomerID    string         `json:"customer_id"`
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Balances      []domain.Money `json:"balances"`
	Totals        []domain.Money `json:"totals"`
	TotalBalances []domain.Money `json:"total_balances"`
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
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "customer summary requested",
		"customer-id", customerID,
		"account-count", len(accounts),
	)

	// Fetch every account's balance from the ledger concurrently: each
	// call is a slow network round trip, so doing them one after the
	// other would make latency grow linearly with the number of accounts.
	type balanceResult struct {
		money domain.Money
		err   error
	}
	results := make(chan balanceResult, len(accounts))
	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(accountID string) {
			defer wg.Done()
			money, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{money: money, err: err}
		}(account.ID)
	}
	wg.Wait()
	close(results)

	totalsByCurrency := make(map[domain.Currency]int64)
	var fetchErr error
	for result := range results {
		if result.err != nil {
			if fetchErr == nil {
				fetchErr = result.err
			}
			continue
		}
		totalsByCurrency[result.money.Currency] += result.money.Amount
	}
	if fetchErr != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances for customer summary failed",
			"customer-id", customerID, "error", fetchErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	currencies := make([]domain.Currency, 0, len(totalsByCurrency))
	for currency := range totalsByCurrency {
		currencies = append(currencies, currency)
	}
	slices.Sort(currencies)

	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{
			Amount:   totalsByCurrency[currency],
			Currency: currency,
		})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"customer-name", customer.Name,
		"account-count", len(accounts),
		"currency-count", len(totals),
		"totals", totals,
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID:    customer.ID,
		ID:            customer.ID,
		Name:          customer.Name,
		Balances:      totals,
		Totals:        totals,
		TotalBalances: totals,
	})
}
