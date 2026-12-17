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
		s.log.WarnContext(ctx, "summary requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "getting customer for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "fetching ledger balances for customer summary",
		"customer-id", customerID, "account-count", len(accounts))

	ledgerBalances := make([]domain.Money, len(accounts))
	fetchErrors := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			ledgerBalances[i], fetchErrors[i] = s.ledger.Balance(ctx, account.ID)
		})
	}
	wg.Wait()

	for i, err := range fetchErrors {
		if err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance for summary failed",
				"customer-id", customerID, "account-id", accounts[i].ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totals := make(map[domain.Currency]int64, len(ledgerBalances))
	for _, balance := range ledgerBalances {
		totals[balance.Currency] += balance.Amount
	}
	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(balances, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID, "account-count", len(accounts), "currency-count", len(balances))
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
