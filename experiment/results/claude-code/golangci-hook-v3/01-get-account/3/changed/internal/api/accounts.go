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

// accountHibernating is the 423 body for a hibernating account, so the app
// can tell the customer since when it sleeps and what waking it up costs.
type accountHibernating struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single open account.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accountID := r.PathValue("id")

	account, err := s.store.Account(accountID)
	if err != nil {
		if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.InfoContext(ctx, "hibernating account requested",
				"account-id", accountID,
				"hibernating-since", hibernating.Since,
				"wake-up-fee", hibernating.WakeUpFee.String(),
			)
			writeJSON(w, http.StatusLocked, accountHibernating{
				Error:            "account is hibernating",
				AccountID:        hibernating.AccountID,
				HibernatingSince: hibernating.Since,
				WakeUpFee:        hibernating.WakeUpFee,
			})
			return
		}
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "unknown account requested", "account-id", accountID)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.InfoContext(ctx, "closed account requested", "account-id", accountID)
			writeError(w, http.StatusGone, "account closed")
		default:
			s.log.ErrorContext(ctx, "fetching account failed", "account-id", accountID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID, "customer-id", account.CustomerID)
	writeJSON(w, http.StatusOK, account)
}
