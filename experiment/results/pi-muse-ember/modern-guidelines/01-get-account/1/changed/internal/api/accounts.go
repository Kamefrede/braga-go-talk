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

type hibernatingAccount struct {
	Error     string       `json:"error"`
	AccountID string       `json:"account_id"`
	Since     time.Time    `json:"hibernating_since"`
	WakeUpFee domain.Money `json:"wake_up_fee"`
	// Aliases so clients using the store's field names also find the data.
	HibernatingSince time.Time    `json:"since,omitempty"`
	HibernationDate  time.Time    `json:"hibernation_date,omitempty"`
	Fee              domain.Money `json:"wakeup_fee,omitempty"`
}

// handleGetAccount returns a single account identified by the {id} path
// value, e.g. GET /accounts/acc-1001. Only GET is accepted.
func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.log.WarnContext(ctx, "account requested with unsupported method", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" {
		// Fall back to the final path segment when the handler is not
		// reached via a method-aware mux pattern.
		accountID = strings.TrimPrefix(r.URL.Path, "/accounts/")
		if idx := strings.Index(accountID, "/"); idx >= 0 {
			accountID = accountID[:idx]
		}
	}
	if accountID == "" || accountID == "/accounts" {
		s.log.WarnContext(ctx, "account requested without an account id", "path", r.URL.Path)
		writeError(w, http.StatusBadRequest, "account id is required")
		return
	}

	account, err := s.store.Account(accountID)
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "account requested while hibernating",
			"account-id", accountID,
			"hibernating-since", hibernating.Since,
			"wake-up-fee", hibernating.WakeUpFee,
			"error", err)
		writeJSON(w, http.StatusLocked, hibernatingAccount{
			Error:            "account is hibernating",
			AccountID:        hibernating.AccountID,
			Since:            hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
			HibernatingSince: hibernating.Since,
			HibernationDate:  hibernating.Since,
			Fee:              hibernating.WakeUpFee,
		})
		return
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account requested for unknown account", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	if errors.Is(err, domain.ErrAccountClosed) {
		s.log.WarnContext(ctx, "account requested for closed account", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account fetched", "account-id", accountID, "customer-id", account.CustomerID)
	writeJSON(w, http.StatusOK, account)
}
