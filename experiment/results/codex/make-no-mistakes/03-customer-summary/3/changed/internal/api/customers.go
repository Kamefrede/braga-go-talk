package api

import (
	"context"
	"errors"
	"maps"
	"math"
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
	id := r.URL.Query().Get("customer_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}
	log := s.log.With("customer-id", id)
	customer, err := s.store.Customer(id)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		log.WarnContext(ctx, "summary requested for unknown customer")
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		log.ErrorContext(ctx, "customer lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	accounts, err := s.store.AccountsByCustomer(id)
	if err != nil {
		log.ErrorContext(ctx, "listing accounts failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	balances, err := s.ledgerBalances(ctx, accounts)
	if err != nil {
		log.ErrorContext(ctx, "fetching ledger balances failed", "error", err)
		writeError(w, http.StatusBadGateway, "ledger unavailable")
		return
	}
	totals := make(map[domain.Currency]int64)
	for _, b := range balances {
		total := totals[b.Currency]
		if (b.Amount > 0 && total > math.MaxInt64-b.Amount) || (b.Amount < 0 && total < math.MinInt64-b.Amount) {
			log.ErrorContext(ctx, "balance total overflow", "currency", b.Currency)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		totals[b.Currency] = total + b.Amount
	}
	summary := customerSummary{CustomerID: customer.ID, Name: customer.Name, Balances: make([]domain.Money, 0, len(totals))}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary.Balances = append(summary.Balances, domain.Money{Currency: currency, Amount: totals[currency]})
	}
	log.InfoContext(ctx, "customer summary generated", "account-count", len(accounts), "currency-count", len(totals))
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) ledgerBalances(ctx context.Context, accounts []domain.Account) ([]domain.Money, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Bound concurrent calls per request. Each worker writes to distinct slots.
	balances := make([]domain.Money, len(accounts))
	workers := min(16, len(accounts))
	var wg sync.WaitGroup
	for start := range workers {
		wg.Go(func() {
			for i := start; i < len(accounts); i += workers {
				if ctx.Err() != nil {
					return
				}
				balance, err := s.ledger.Balance(ctx, accounts[i].ID)
				if err != nil {
					cancel(err)
					return
				}
				balances[i] = balance
			}
		})
	}
	wg.Wait()
	return balances, context.Cause(ctx)
}
