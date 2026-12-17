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
	if err != nil {
		if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.WarnContext(ctx, "account hibernating", "account-id", accountID, "hibernating-since", hib.Since, "wake-up-fee", hib.WakeUpFee)
			writeJSON(w, http.StatusLocked, hibernatingAccount{
				Error:            "account hibernating",
				AccountID:        hib.AccountID,
				HibernatingSince: hib.Since,
				Since:            hib.Since,
				WakeUpFee:        hib.WakeUpFee,
			})
			return
		}
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "account not found", "account-id", accountID)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "account closed", "account-id", accountID)
			writeError(w, http.StatusGone, "account closed")
		default:
			s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "account retrieved", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
