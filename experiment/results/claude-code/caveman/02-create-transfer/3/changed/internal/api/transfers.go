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
const maxTransferRequestBytes = 1 << 16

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

	from, ok := s.lookupTransferAccount(w, r, req.FromAccount, "from_account")
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, req.ToAccount, "to_account")
	if !ok {
		return
	}

	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(t.Amount)
		settlesOn := domain.NextBusinessDay(t.CreatedAt)
		t.Fee = &fee
		t.SettlesOn = &settlesOn
	}

	logAttrs := []any{
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
	}
	if err := s.store.ApplyTransfer(t); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	if t.Fee != nil {
		logAttrs = append(logAttrs, "fee", t.Fee.Amount, "settles-on", t.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, t)
}

// lookupTransferAccount fetches an account taking part in a transfer. On
// failure it writes the error response and returns false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id, field string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer references unknown account", "field", field, "account-id", id)
		writeError(w, http.StatusNotFound, fmt.Sprintf("%s: account not found", field))
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer references closed account", "field", field, "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s: account closed", field))
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer references hibernating account",
			"field", field, "account-id", id, "hibernating-since", hibernating.Since.Format(time.DateOnly))
		writeError(w, http.StatusConflict, fmt.Sprintf("%s: account is hibernating; waking it up costs %s",
			field, hibernating.WakeUpFee))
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
		// The accounts existed a moment ago, so one was closed or put to
		// sleep in the meantime.
		return http.StatusConflict, "account is no longer active"
	case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
