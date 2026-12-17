package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"grumblewick/internal/domain"
)

type accountList struct {
	CustomerID string           `json:"customer_id"`
	Accounts   []domain.Account `json:"accounts"`
}

type hibernatingResponse struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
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

// handleGetAccount returns a single account.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/accounts/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "account not found")
		return
	}

	account, err := s.store.Account(id)
	var hibernating *domain.AccountHibernatingError
	if errors.As(err, &hibernating) {
		slog.Info("hibernating account requested", "accountID", id)
		writeJSON(w, http.StatusLocked, hibernatingResponse{
			Error:            "account is hibernating",
			AccountID:        hibernating.AccountID,
			HibernatingSince: hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
		})
		return
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.Warn("unknown account requested", "account_id", id)
		writeError(w, http.StatusNotFound, "account not found")
		return
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.Info("closed account requested", "account_id", id)
		writeError(w, http.StatusGone, "account closed")
		return
	case err != nil:
		s.log.Error("fetching account failed", "account_id", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.Info("account fetched", "account_id", id)
	writeJSON(w, http.StatusOK, account)
}
