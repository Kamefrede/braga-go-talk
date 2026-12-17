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
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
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

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err)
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
	// Transfers between two accounts of the same customer are free and
	// settle immediately; transfers to another customer carry the
	// standard fee and settle on the next business day.
	if fromAccount.CustomerID != toAccount.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", string(transfer.Amount.Currency),
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps domain/store errors to HTTP status codes.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
	switch {
	case errors.Is(err, domain.ErrAccountNotFound) || errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account closed", "error", err)
		writeError(w, http.StatusConflict, "account closed")
	case hibernating:
		s.log.WarnContext(ctx, "transfer account hibernating", "error", err)
		writeError(w, http.StatusConflict, "account is hibernating")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer insufficient funds", "error", err)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrSameAccount) || errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrCurrencyMismatch) || errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer rejected", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
