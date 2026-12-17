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

// accountHibernating is the body of a 423 response for a hibernating
// account, giving the app what it needs to offer a wake-up.
type accountHibernating struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single open account, identified by the {id}
// path segment of GET /accounts/{id}.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	accountID := r.PathValue("id")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "account id is required")
		return
	}

	account, err := s.store.Account(accountID)
	var hibernating *domain.AccountHibernatingError
	switch {
	case err == nil:
		s.log.InfoContext(ctx, "account fetched", "account-id", accountID)
		writeJSON(w, http.StatusOK, account)
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "unknown account requested", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.InfoContext(ctx, "closed account requested", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
	case errors.As(err, &hibernating):
		s.log.InfoContext(ctx, "hibernating account requested",
			"account-id", accountID,
			"hibernating-since", hibernating.Since.Format(time.DateOnly),
			"wake-up-fee", hibernating.WakeUpFee.String(),
		)
		writeJSON(w, http.StatusLocked, accountHibernating{
			Error:            "account hibernating",
			AccountID:        hibernating.AccountID,
			HibernatingSince: hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
		})
	default:
		s.log.ErrorContext(ctx, "fetching account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
