package api

import (
	"errors"
	"net/http"
	"path"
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
		s.log.WarnContext(ctx, "get account called with unsupported method", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" {
		accountID = r.PathValue("account_id")
	}
	if accountID == "" {
		accountID = r.PathValue("accountId")
	}
	if accountID == "" {
		accountID = r.PathValue("accountID")
	}
	if accountID == "" {
		// Fall back to the final path segment (e.g. /accounts/acc-1001) so
		// the handler also works when called without a mux path value.
		if segment := path.Base(r.URL.Path); segment != "." && segment != "/" && segment != "accounts" {
			accountID = segment
		}
	}
	if accountID == "" {
		s.log.WarnContext(ctx, "get account called without account id", "path", r.URL.Path)
		writeError(w, http.StatusBadRequest, "account id is required")
		return
	}

	account, err := s.store.Account(accountID)
	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernatingErr):
		s.log.WarnContext(ctx, "account requested while hibernating", "account-id", accountID, "hibernating-since", hibernatingErr.Since, "wake-up-fee", hibernatingErr.WakeUpFee)
		writeJSON(w, http.StatusLocked, accountHibernatingResponse{
			Error:            "account hibernating",
			AccountID:        accountID,
			HibernatingSince: hibernatingErr.Since,
			Since:            hibernatingErr.Since,
			WakeUpFee:        hibernatingErr.WakeUpFee,
		})
		return
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "account requested but not found", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
		return
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "closed account requested", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
		return
	case err != nil:
		s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account retrieved", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
