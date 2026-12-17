package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferRequestBytes bounds the size of a transfer request body.
const maxTransferRequestBytes = 64 << 10

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a valid transfer JSON object")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Look both accounts up first: we need their owners to price the
	// transfer, and the lookups report closed and hibernating accounts
	// precisely.
	from, ok := s.lookupTransferAccount(w, r, "from_account", req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, "to_account", req.ToAccount)
	if !ok {
		return
	}

	createdAt := time.Now().UTC()
	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   createdAt,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(t.Amount)
		settlesOn := domain.NextBusinessDay(createdAt)
		t.Fee = &fee
		t.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(t); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed",
				"transfer-id", t.ID, "from-account", t.FromAccount, "to-account", t.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected",
				"transfer-id", t.ID, "from-account", t.FromAccount, "to-account", t.ToAccount,
				"currency", t.Amount.Currency, "status", status, "error", err)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
		"cross-customer", t.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, t)
}

// lookupTransferAccount fetches an account taking part in a transfer. If the
// account can't be used it writes the error response and returns false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, field, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer names unknown account", "field", field, "account-id", id)
		writeError(w, http.StatusNotFound, fmt.Sprintf("%s: account not found", field))
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer names closed account", "field", field, "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s: account closed", field))
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer names hibernating account", "field", field, "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s: %s; waking it up costs %s",
			field, hibernating.Error(), hibernating.WakeUpFee))
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "field", field, "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
	return domain.Account{}, false
}

// transferErrorStatus maps an error from store.ApplyTransfer to an HTTP
// status and a client-facing message.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		// The accounts were usable a moment ago; one was closed or put to
		// sleep in the meantime.
		return http.StatusConflict, "account is no longer available for transfers"
	case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
