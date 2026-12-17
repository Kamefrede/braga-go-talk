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

type accountHibernatingResponse struct {
	Error            string       `json:"error"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	Since            time.Time    `json:"since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single account.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.log.WarnContext(ctx, "account requested with unsupported method", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id := r.PathValue("id")
	if id == "" { // direct handler calls bypass ServeMux pattern values
		id = strings.TrimPrefix(r.URL.Path, "/accounts/")
	}

	account, err := s.store.Account(id)
	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernatingErr):
		s.log.WarnContext(ctx, "account requested while hibernating", "account-id", id, "hibernating-since", hibernatingErr.Since, "wake-up-fee", hibernatingErr.WakeUpFee)
		writeJSON(w, http.StatusLocked, accountHibernatingResponse{
			Error:            "account hibernating",
			HibernatingSince: hibernatingErr.Since,
			Since:            hibernatingErr.Since,
			WakeUpFee:        hibernatingErr.WakeUpFee,
		})
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "account requested but not found", "account-id", id)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "account requested but closed", "account-id", id)
		writeError(w, http.StatusGone, "account closed")
	case err != nil:
		s.log.ErrorContext(ctx, "getting account failed", "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		s.log.InfoContext(ctx, "account retrieved", "account-id", id)
		writeJSON(w, http.StatusOK, account)
	}
}
