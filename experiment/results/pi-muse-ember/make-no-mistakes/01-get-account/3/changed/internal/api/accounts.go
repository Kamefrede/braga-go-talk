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

// accountHibernatingResponse is returned for a hibernating account. It
// carries the hibernation date and wake-up fee so the app can show them
// (and offer to wake the account up) to the customer.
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
		s.log.WarnContext(ctx, "get account called with wrong method", "method", r.Method)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" {
		// Fall back to parsing the path, in case the handler is invoked
		// without going through the mux pattern.
		accountID = strings.TrimPrefix(r.URL.Path, "/accounts/")
	}
	if accountID == "" || strings.Contains(accountID, "/") {
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		return
	}

	account, err := s.store.Account(accountID)
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account requested but not found", "account-id", accountID)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		return
	}
	if errors.Is(err, domain.ErrAccountClosed) {
		s.log.WarnContext(ctx, "account requested but closed", "account-id", accountID)
		writeError(w, http.StatusGone, domain.ErrAccountClosed.Error())
		return
	}
	var hibernatingErr *domain.AccountHibernatingError
	if errors.As(err, &hibernatingErr) {
		s.log.WarnContext(ctx, "account requested but hibernating",
			"account-id", accountID,
			"hibernating-since", hibernatingErr.Since)
		writeJSON(w, http.StatusLocked, accountHibernatingResponse{
			Error:            hibernatingErr.Error(),
			AccountID:        hibernatingErr.AccountID,
			HibernatingSince: hibernatingErr.Since,
			Since:            hibernatingErr.Since,
			WakeUpFee:        hibernatingErr.WakeUpFee,
		})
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
