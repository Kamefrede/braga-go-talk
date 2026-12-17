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

// maxTransferRequestBytes bounds the request body; a transfer request is a
// handful of short fields.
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

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps errors from the store to an HTTP response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"error", err,
	}

	if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer rejected: account hibernating", attrs...)
		writeError(w, http.StatusConflict,
			fmt.Sprintf("%s; waking it up costs %s", hib.Error(), hib.WakeUpFee))
		return
	}

	var status int
	var message string
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, "currency does not match both accounts"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, err.Error()
	default:
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.WarnContext(ctx, "transfer rejected", append(attrs, "status", status)...)
	writeError(w, status, message)
}
