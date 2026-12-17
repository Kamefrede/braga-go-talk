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

type hibernatingAccountResponse struct {
	Error            string       `json:"error"`
	Since            time.Time    `json:"since"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
}

// handleGetAccount returns a single account.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx := r.Context()
	accountID := r.PathValue("id")
	if accountID == "" {
		accountID = strings.TrimPrefix(r.URL.Path, "/accounts/")
	}

	account, err := s.store.Account(accountID)
	if err != nil {
		var hibernatingErr *domain.AccountHibernatingError
		if errors.As(err, &hibernatingErr) {
			s.log.WarnContext(ctx, "account is hibernating", "account-id", accountID, "since", hibernatingErr.Since)
			writeJSON(w, http.StatusLocked, hibernatingAccountResponse{
				Error:            hibernatingErr.Error(),
				Since:            hibernatingErr.Since,
				HibernatingSince: hibernatingErr.Since,
				WakeUpFee:        hibernatingErr.WakeUpFee,
			})
			return
		}
		if errors.Is(err, domain.ErrAccountNotFound) {
			s.log.WarnContext(ctx, "account not found", "account-id", accountID)
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		if errors.Is(err, domain.ErrAccountClosed) {
			s.log.WarnContext(ctx, "account is closed", "account-id", accountID)
			writeError(w, http.StatusGone, "account closed")
			return
		}
		s.log.ErrorContext(ctx, "fetching account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID)
	writeJSON(w, http.StatusOK, account)
}
