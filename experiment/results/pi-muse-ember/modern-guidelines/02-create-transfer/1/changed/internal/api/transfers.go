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
		s.log.WarnContext(ctx, "create transfer requested with invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "create transfer requested with unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, "unknown currency")
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}

	// Resolve both accounts up front: besides validating them, we need their
	// owners to decide whether the transfer is free and immediate (same
	// customer) or carries a fee and settles on the next business day
	// (different customers).
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		transferError(w, s, r, err, req)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		transferError(w, s, r, err, req)
		return
	}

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
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		transferError(w, s, r, err, req)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"same-customer", from.CustomerID == to.CustomerID)
	writeJSON(w, http.StatusCreated, transfer)
}

// transferError maps a store error from creating a transfer onto an HTTP
// status code, logging client mistakes at warn level and unexpected
// failures at error level.
func transferError(w http.ResponseWriter, s *Server, r *http.Request, err error, req transferRequest) {
	ctx := r.Context()
	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"error", err,
	}

	_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer requested for unknown account", attrs...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer requested for closed account", attrs...)
		writeError(w, http.StatusConflict, "account closed")
	case hibernating:
		s.log.WarnContext(ctx, "transfer requested for hibernating account", attrs...)
		writeError(w, http.StatusConflict, "account hibernating")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer requested with insufficient funds", attrs...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer requested with invalid amount", attrs...)
		writeError(w, http.StatusBadRequest, "amount must be positive")
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer requested between same account", attrs...)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer requested with currency mismatch", attrs...)
		writeError(w, http.StatusBadRequest, "currency mismatch")
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer requested with unknown currency", attrs...)
		writeError(w, http.StatusBadRequest, "unknown currency")
	default:
		s.log.ErrorContext(ctx, "creating transfer failed", attrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
