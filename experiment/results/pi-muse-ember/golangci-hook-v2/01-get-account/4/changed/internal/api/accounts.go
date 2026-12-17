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

// hibernatingAccountResponse describes a hibernating account so the app
// can show when it went to sleep and what waking it up costs.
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
	accountID := r.PathValue("id")

	account, err := s.store.Account(accountID)
	if err != nil {
		var hibernatingErr *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "account requested for unknown account", "account-id", accountID)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "account requested for closed account", "account-id", accountID)
			writeError(w, http.StatusGone, "account closed")
		case errors.As(err, &hibernatingErr):
			s.log.WarnContext(ctx, "account requested for hibernating account", "account-id", accountID, "hibernating-since", hibernatingErr.Since, "wake-up-fee", hibernatingErr.WakeUpFee.String())
			writeJSON(w, http.StatusLocked, hibernatingAccountResponse{
				Error:            "account hibernating",
				AccountID:        hibernatingErr.AccountID,
				HibernatingSince: hibernatingErr.Since,
				Since:            hibernatingErr.Since,
				WakeUpFee:        hibernatingErr.WakeUpFee,
			})
		default:
			s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "account retrieved", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
