package api

import (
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
		s.log.WarnContext(ctx, "transfer request has invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// The accounts are needed to tell whether this is a transfer between
	// two accounts of the same customer (free, settling immediately) or
	// between different customers (standard fee, next business day).
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeAccountError(w, r, req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeAccountError(w, r, req.ToAccount, err)
		return
	}

	now := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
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
		transfer.Fee = new(fee)
		transfer.SettlesOn = new(settlesOn)
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, transfer, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"from-customer-id", from.CustomerID,
		"to-customer-id", to.CustomerID,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeAccountError maps errors from looking up one of the transfer's
// accounts to a status code and logs the rejection.
func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	ctx := r.Context()
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer references hibernating account",
			"account-id", accountID, "hibernating-since", hibernating.Since, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "account is hibernating")
		return
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer references unknown account",
			"account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer references closed account",
			"account-id", accountID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "account is closed")
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed",
			"account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// writeTransferError maps errors from recording the transfer to a status
// code and logs the rejection.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, transfer domain.Transfer, err error) {
	ctx := r.Context()
	logArgs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"error", err,
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", logArgs...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected for insufficient funds", logArgs...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	default:
		s.log.ErrorContext(ctx, "recording transfer failed", logArgs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
