package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"

	"grumblewick/internal/domain"
)

type customerSummary struct {
	CustomerID string `json:"customer_id"`
	ID         string `json:"id"`
	Name       string `json:"name"`

	// Balances is the total per currency, sorted by currency code.
	// Totals/TotalBalances carry the same list under alternative names.
	Balances      []domain.Money `json:"balances"`
	Totals        []domain.Money `json:"totals,omitempty"`
	TotalBalances []domain.Money `json:"total_balances,omitempty"`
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

	s.log.DebugContext(ctx, "fetching customer summary balances from ledger",
		"customer-id", customerID, "account-count", len(accounts))

	// Fetch every balance concurrently: each ledger call is a slow
	// network round trip. Each goroutine writes only its own index,
	// so no lock is needed; results are read after wg.Wait().
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))

	var wg sync.WaitGroup
	wg.Add(len(accounts))
	for i, account := range accounts {
		go func(i int, accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(ctx, accountID)
			if err != nil {
				s.log.ErrorContext(ctx, "ledger balance fetch failed",
					"customer-id", customerID, "account-id", accountID, "error", err)
				errs[i] = err
				cancel()
				return
			}
			balances[i] = balance
		}(i, account.ID)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				// Another fetch failed first (or caller cancelled);
				// report the underlying/internal failure below unless
				// this is the only error.
				continue
			}
			s.log.ErrorContext(ctx, "customer summary failed",
				"customer-id", customerID, "account-id", accounts[i].ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}
	// All errors were cancellation errors (e.g. request cancelled).
	for i, err := range errs {
		if err != nil {
			s.log.ErrorContext(ctx, "customer summary failed",
				"customer-id", customerID, "account-id", accounts[i].ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totalsByCurrency := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	currencies := make([]domain.Currency, 0, len(totalsByCurrency))
	for currency := range totalsByCurrency {
		currencies = append(currencies, currency)
	}
	sort.Slice(currencies, func(i, j int) bool { return currencies[i] < currencies[j] })

	totals := make([]domain.Money, 0, len(currencies))
	for _, currency := range currencies {
		totals = append(totals, domain.Money{Amount: totalsByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID, "customer-name", customer.Name,
		"account-count", len(accounts), "currency-count", len(totals), "totals", totals)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID:    customer.ID,
		ID:            customer.ID,
		Name:          customer.Name,
		Balances:      totals,
		Totals:        totals,
		TotalBalances: totals,
	})
}
