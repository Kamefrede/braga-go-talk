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

// hibernatingAccountResponse is returned for a hibernating account. Since
// mirrors HibernatingSince, matching the field names on
// domain.AccountHibernatingError.
type hibernatingAccountResponse struct {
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
		w.Header().Set("Allow", http.MethodGet)
		s.log.WarnContext(ctx, "method not allowed for account", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" {
		// Fall back to the URL path when called outside the router
		// (the router normally supplies the id via PathValue).
		accountID, _ = strings.CutPrefix(r.URL.Path, "/accounts/")
		accountID = strings.TrimSuffix(accountID, "/")
	}
	if accountID == "" {
		s.log.WarnContext(ctx, "account requested without id")
		writeError(w, http.StatusNotFound, "account not found")
		return
	}

	account, err := s.store.Account(accountID)
	if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "hibernating account requested",
			"account-id", accountID,
			"hibernating-since", hib.Since,
			"wake-up-fee", hib.WakeUpFee)
		writeJSON(w, http.StatusLocked, hibernatingAccountResponse{
			Error:            "account hibernating",
			AccountID:        hib.AccountID,
			HibernatingSince: hib.Since,
			Since:            hib.Since,
			WakeUpFee:        hib.WakeUpFee,
		})
		return
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account requested for unknown account", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	if errors.Is(err, domain.ErrAccountClosed) {
		s.log.WarnContext(ctx, "closed account requested", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account retrieved", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
