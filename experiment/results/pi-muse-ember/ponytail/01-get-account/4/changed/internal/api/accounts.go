package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"grumblewick/internal/domain"
)

type accountList struct {
	CustomerID string           `json:"customer_id"`
	Accounts   []domain.Account `json:"accounts"`
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	customerID := r.URL.Query().Get("customer_id")
	if customerID == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}

	accounts, err := s.store.AccountsByCustomer(customerID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		s.log.WarnContext(ctx, "accounts requested for unknown customer", "customer-id", customerID)
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "listing accounts failed", "customer-id", customerID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "accounts listed", "customer-id", customerID, "account-count", len(accounts))
	writeJSON(w, http.StatusOK, accountList{CustomerID: customerID, Accounts: accounts})
}

type hibernatingAccount struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	Since            time.Time    `json:"since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single account.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		s.log.WarnContext(ctx, "account request with unsupported method", "method", r.Method)
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		id = strings.Trim(strings.TrimPrefix(r.URL.Path, "/accounts/"), "/")
	}

	account, err := s.store.Account(id)
	var hibErr *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibErr):
		s.log.WarnContext(ctx, "account is hibernating", "account-id", id, "hibernating-since", hibErr.Since, "wake-up-fee", hibErr.WakeUpFee)
		writeJSON(w, http.StatusLocked, hibernatingAccount{
			Error:            "account hibernating",
			AccountID:        hibErr.AccountID,
			HibernatingSince: hibErr.Since,
			Since:            hibErr.Since,
			WakeUpFee:        hibErr.WakeUpFee,
		})
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "account requested but not found", "account-id", id)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "closed account requested", "account-id", id)
		writeError(w, http.StatusGone, "account closed")
	case err != nil:
		s.log.ErrorContext(ctx, "getting account failed", "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		s.log.InfoContext(ctx, "account retrieved", "account-id", id)
		writeJSON(w, http.StatusOK, account)
	}
}
