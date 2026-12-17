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

// hibernatingAccount is the 423 body for a hibernating account.
// Since repeats HibernatingSince under the error's own field name.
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
		w.Header().Set("Allow", http.MethodGet)
		s.log.WarnContext(ctx, "account request with unsupported method", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" { // direct calls bypassing the mux have no path value
		accountID = strings.TrimPrefix(r.URL.Path, "/accounts/")
	}
	if accountID == "" || strings.Contains(accountID, "/") {
		writeError(w, http.StatusBadRequest, "account id is required")
		return
	}

	account, err := s.store.Account(accountID)
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "account requested for unknown account", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
		return
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "account requested for closed account", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
		return
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "account requested while hibernating", "account-id", accountID, "hibernating-since", hibernating.Since, "wake-up-fee", hibernating.WakeUpFee)
		writeJSON(w, http.StatusLocked, hibernatingAccount{
			Error:            "account hibernating",
			AccountID:        hibernating.AccountID,
			HibernatingSince: hibernating.Since,
			Since:            hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
		})
		return
	case err != nil:
		s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID, "customer-id", account.CustomerID)
	writeJSON(w, http.StatusOK, account)
}
