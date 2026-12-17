package api

import (
	"errors"
	"net/http"
	"slices"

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
		s.log.ErrorContext(ctx, "listing accounts for customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every account's balance from the ledger concurrently: each
	// call is a slow network round trip, so fetching them one after the
	// other would needlessly scale latency with the number of accounts.
	// Results come back over a buffered channel so goroutines never block
	// on send, and aggregation happens only in this goroutine, keeping it
	// free of data races.
	type balanceResult struct {
		money domain.Money
		err   error
	}
	results := make(chan balanceResult, len(accounts))
	for _, account := range accounts {
		go func(accountID string) {
			money, err := s.ledger.Balance(ctx, accountID)
			results <- balanceResult{money: money, err: err}
		}(account.ID)
	}

	totals := make(map[domain.Currency]int64)
	var fetchErr error
	for range accounts {
		res := <-results
		if res.err != nil {
			if fetchErr == nil {
				fetchErr = res.err
			}
			continue
		}
		totals[res.money.Currency] += res.money.Amount
	}
	if fetchErr != nil {
		s.log.ErrorContext(ctx, "fetching ledger balances for customer summary failed", "customer-id", customerID, "account-count", len(accounts), "error", fetchErr)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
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

	s.log.InfoContext(ctx, "customer summary served", "customer-id", customerID, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
