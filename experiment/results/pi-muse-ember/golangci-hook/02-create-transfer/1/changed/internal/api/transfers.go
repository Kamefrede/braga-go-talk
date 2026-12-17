package api

import (
	"context"
	"encoding/json"
	"errors"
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

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Look up both accounts to decide whether the transfer is between two
	// accounts of the same customer (free, settles immediately) or of
	// different customers (standard fee, settles next business day).
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, req)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, req)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err, req)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps a store error to an HTTP status code and logs it.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error, req transferRequest) {
	status := http.StatusInternalServerError
	message := "internal error"
	_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, "account closed"
	case hibernating:
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, err.Error()
	}

	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"error", err,
	}
	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
