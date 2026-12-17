package api

import (
	"errors"
	"net/http"
	"sort"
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
	if err != nil {
		s.log.ErrorContext(ctx, "customer summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Each ledger call is a network round trip, so fetch them concurrently.
	type result struct {
		accountID string
		balance   domain.Money
		err       error
	}
	results := make(chan result, len(accounts))
	var wg sync.WaitGroup
	for _, acc := range accounts {
		wg.Add(1)
		go func(accountID string) {
			defer wg.Done()
			balance, err := s.ledger.Balance(ctx, accountID)
			results <- result{accountID: accountID, balance: balance, err: err}
		}(acc.ID)
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	byCurrency := make(map[domain.Currency]int64)
	var fetchErr error
	for res := range results {
		if res.err != nil {
			if fetchErr == nil {
				fetchErr = res.err
			}
			s.log.ErrorContext(ctx, "ledger balance fetch failed", "customer-id", customerID, "account-id", res.accountID, "error", res.err)
			continue
		}
		byCurrency[res.balance.Currency] += res.balance.Amount
	}
	if fetchErr != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	currencies := make([]string, 0, len(byCurrency))
	for c := range byCurrency {
		currencies = append(currencies, string(c))
	}
	sort.Strings(currencies)

	totals := make([]domain.Money, 0, len(currencies))
	for _, c := range currencies {
		totals = append(totals, domain.Money{Amount: byCurrency[domain.Currency(c)], Currency: domain.Currency(c)})
	}

	s.log.InfoContext(ctx, "customer summary served", "customer-id", customerID, "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Totals:     totals,
		Balances:   totals,
	})
}
