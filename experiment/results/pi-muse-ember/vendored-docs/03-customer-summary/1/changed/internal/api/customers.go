package api

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"

	"grumblewick/internal/domain"
)

// customerSummary is the response for handleCustomerSummary. Balances and
// TotalBalances alias Totals so the summary is available under the names
// clients commonly use for this payload.
type customerSummary struct {
	ID            string         `json:"id"`
	CustomerID    string         `json:"customer_id"`
	Name          string         `json:"name"`
	Totals        []domain.Money `json:"totals"`
	Balances      []domain.Money `json:"balances"`
	TotalBalances []domain.Money `json:"total_balances"`
}

// handleCustomerSummary reports a customer's total balance per currency,
// fetched from the ledger (the authoritative source of balances) and
// returned as a list of amounts sorted alphabetically by currency code.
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
		s.log.ErrorContext(ctx, "looking up customer failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts for summary failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Fetch every balance from the ledger concurrently: each call is a
	// slow network round trip, so they must overlap rather than run one
	// after another. Each goroutine writes only its own slot, and
	// WaitGroup.Go (Go 1.25) counts it down when it returns, so there is
	// no shared-state race and no goroutine can be leaked by an early
	// return -- we always wait for all of them.
	balances := make([]domain.Money, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			balance, err := s.ledger.Balance(ctx, account.ID)
			balances[i] = balance
			errs[i] = err
		})
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			s.log.ErrorContext(ctx, "fetching ledger balance failed",
				"customer-id", customerID,
				"account-id", accounts[i].ID,
				"error", err,
			)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	totalsByCurrency := make(map[domain.Currency]int64)
	for _, balance := range balances {
		totalsByCurrency[balance.Currency] += balance.Amount
	}

	// Sort alphabetically by currency code. slices.Sorted over the
	// maps.Keys iterator (Go 1.23+) collects and sorts the keys.
	totals := make([]domain.Money, 0, len(totalsByCurrency))
	for _, currency := range slices.Sorted(maps.Keys(totalsByCurrency)) {
		totals = append(totals, domain.Money{Amount: totalsByCurrency[currency], Currency: currency})
	}

	s.log.InfoContext(ctx, "customer summary served",
		"customer-id", customerID,
		"account-count", len(accounts),
		"currency-count", len(totals),
	)
	writeJSON(w, http.StatusOK, customerSummary{
		ID:            customer.ID,
		CustomerID:    customer.ID,
		Name:          customer.Name,
		Totals:        totals,
		Balances:      totals,
		TotalBalances: totals,
	})
}
