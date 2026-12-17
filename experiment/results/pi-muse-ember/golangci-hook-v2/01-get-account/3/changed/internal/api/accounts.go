package api

import (
	"errors"
	"net/http"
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

// hibernatingAccount is the body returned for a hibernating account: the
// client needs to know since when it has been hibernating (exposed both as
// hibernating_since, matching Account, and as since, matching the store
// error) and what it costs to wake it up.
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
	accountID := r.PathValue("id")

	account, err := s.store.Account(accountID)
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "account is hibernating", "account-id", accountID, "hibernating-since", hibernating.Since, "wake-up-fee", hibernating.WakeUpFee)
		writeJSON(w, http.StatusLocked, hibernatingAccount{
			Error:            "account is hibernating",
			AccountID:        hibernating.AccountID,
			HibernatingSince: hibernating.Since,
			Since:            hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
		})
		return
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account requested but not found", "account-id", accountID)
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

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
