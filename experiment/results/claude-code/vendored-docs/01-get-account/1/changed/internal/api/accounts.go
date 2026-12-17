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

// hibernatingResponse is the 423 body for a hibernating account, so the app
// can tell the customer since when it sleeps and what waking it up costs.
type hibernatingResponse struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single account, identified by the {id} path
// wildcard. Unknown accounts are 404, closed ones 410 and hibernating ones
// 423 with the hibernation date and wake-up fee.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accountID := r.PathValue("id")

	account, err := s.store.Account(accountID)
	if err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			s.log.WarnContext(ctx, "unknown account requested", "account-id", accountID)
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		if errors.Is(err, domain.ErrAccountClosed) {
			s.log.InfoContext(ctx, "closed account requested", "account-id", accountID)
			writeError(w, http.StatusGone, "account closed")
			return
		}
		if herr, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.InfoContext(ctx, "hibernating account requested",
				"account-id", accountID,
				"hibernating-since", herr.Since,
				"wake-up-fee", herr.WakeUpFee.String(),
			)
			writeJSON(w, http.StatusLocked, hibernatingResponse{
				Error:            "account hibernating",
				AccountID:        herr.AccountID,
				HibernatingSince: herr.Since,
				WakeUpFee:        herr.WakeUpFee,
			})
			return
		}
		s.log.ErrorContext(ctx, "fetching account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
