package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

// maxTransferRequestBytes caps the request body; a transfer request is tiny.
const maxTransferRequestBytes = 64 << 10

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, ok := s.transferAccount(ctx, w, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.transferAccount(ctx, w, req.ToAccount)
	if !ok {
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	logAttrs := []any{
		"transfer-id", transfer.ID,
		"from-account-id", transfer.FromAccount,
		"to-account-id", transfer.ToAccount,
		"amount", transfer.Amount.String(),
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	if transfer.Fee != nil {
		logAttrs = append(logAttrs, "fee", transfer.Fee.String(), "settles-on", transfer.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// transferAccount looks up an account taking part in a transfer. If the
// account cannot be used it writes the error response and reports false.
func (s *Server) transferAccount(ctx context.Context, w http.ResponseWriter, id string) (domain.Account, bool) {
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}
	status, message := transferErrorStatus(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unusable", "account-id", id, "error", err)
	}
	writeError(w, status, message)
	return domain.Account{}, false
}

// transferErrorStatus maps a store error to an HTTP status and a message
// that is safe to show to the client.
func transferErrorStatus(err error) (int, string) {
	if h, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", h.Error(), h.WakeUpFee)
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusUnprocessableEntity, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
