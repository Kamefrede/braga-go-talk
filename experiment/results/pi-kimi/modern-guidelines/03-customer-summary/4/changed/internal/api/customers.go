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

type accountBalance struct {
	money domain.Money
	err   error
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
		s.log.ErrorContext(ctx, "listing customer accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	fetched := make([]accountBalance, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			money, err := s.ledger.Balance(ctx, account.ID)
			fetched[i] = accountBalance{money: money, err: err}
		})
	}
	wg.Wait()

	totals := make(map[domain.Currency]int64, len(accounts))
	for i, balance := range fetched {
		if balance.err != nil {
			s.log.ErrorContext(ctx, "fetching customer balance failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", balance.err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[balance.money.Currency] += balance.money.Amount
	}

	balances := make([]domain.Money, 0, len(totals))
	for currency, amount := range totals {
		balances = append(balances, domain.Money{Amount: amount, Currency: currency})
	}
	slices.SortFunc(balances, func(a, b domain.Money) int {
		return cmp.Compare(a.Currency, b.Currency)
	})

	s.log.InfoContext(ctx, "customer summary generated",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(balances),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		CustomerID: customer.ID,
		Name:       customer.Name,
		Balances:   balances,
	})
}
