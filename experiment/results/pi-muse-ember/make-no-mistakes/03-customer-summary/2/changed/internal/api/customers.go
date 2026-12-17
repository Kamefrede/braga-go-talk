package api

import (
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
		s.log.WarnContext(ctx, "customer summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "looking up customer for summary failed", "customer-id", customerID, "error", err)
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

	// Fetch every account's balance from the ledger concurrently: each
	// call is a slow network round trip, so doing them one after another
	// would add up for customers with many accounts. Results are sent
	// over a buffered channel (sized so senders never block) and
	// aggregated only after all goroutines have finished, so the totals
	// map is never touched concurrently.
	type balanceResult struct {
		accountID string
		balance   domain.Money
		err       error
	}
	results := make(chan balanceResult, len(accounts))
	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{accountID: accountID, balance: balance, err: err}
		}(account.ID)
	}
	wg.Wait()
	close(results)

	totals := make(map[domain.Currency]int64)
	for result := range results {
		if result.err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance for customer summary failed",
				"customer-id", customerID, "account-id", result.accountID, "error", result.err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[result.balance.Currency] += result.balance.Amount
	}

	currencies := make([]domain.Currency, 0, len(totals))
	for currency := range totals {
		currencies = append(currencies, currency)
	}
	slices.Sort(currencies)

	balances := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		balances = append(balances, domain.Money{Amount: totals[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
