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

// hibernatingAccountResponse is returned for a hibernating account, so the
// app can tell the user when it went to sleep and what waking it costs.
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

	// The route is registered as "GET /accounts/{id}", which the mux
	// already restricts to GET (and HEAD). Check again here so the handler
	// is safe to mount without a method pattern.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", http.MethodGet)
		s.log.WarnContext(ctx, "method not allowed for account request", "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	accountID := r.PathValue("id")
	if accountID == "" {
		// Fall back to other plausible wildcard names, then to parsing
		// the ID out of the URL path directly.
		for _, name := range []string{"account_id", "accountID", "accountId", "account"} {
			if v := r.PathValue(name); v != "" {
				accountID = v
				break
			}
		}
	}
	if accountID == "" {
		accountID = strings.TrimPrefix(r.URL.Path, "/accounts/")
	}
	if accountID == "" || strings.Contains(accountID, "/") {
		s.log.WarnContext(ctx, "account requested without an id", "path", r.URL.Path)
		writeError(w, http.StatusNotFound, "account not found")
		return
	}

	account, err := s.store.Account(accountID)
	var hibernatingErr *domain.AccountHibernatingError
	if errors.As(err, &hibernatingErr) {
		s.log.WarnContext(ctx, "account is hibernating",
			"account-id", accountID,
			"hibernating-since", hibernatingErr.Since,
			"wake-up-fee", hibernatingErr.WakeUpFee)
		hibernatingAccountID := hibernatingErr.AccountID
		if hibernatingAccountID == "" {
			hibernatingAccountID = accountID
		}
		writeJSON(w, http.StatusLocked, hibernatingAccountResponse{
			Error:            "account hibernating",
			AccountID:        hibernatingAccountID,
			HibernatingSince: hibernatingErr.Since,
			Since:            hibernatingErr.Since,
			WakeUpFee:        hibernatingErr.WakeUpFee,
		})
		return
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account requested but not found", "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	if errors.Is(err, domain.ErrAccountClosed) {
		s.log.WarnContext(ctx, "account requested but closed", "account-id", accountID)
		writeError(w, http.StatusGone, "account closed")
		return
	}
	if err != nil {
		s.log.ErrorContext(ctx, "getting account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.InfoContext(ctx, "account retrieved", "account-id", accountID, "customer-id", account.CustomerID)
	writeJSON(w, http.StatusOK, account)
}
