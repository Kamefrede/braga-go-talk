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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer request has invalid amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has invalid currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, "from-account", req.FromAccount)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, "to-account", req.ToAccount)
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
	if fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err, "transfer-id", transfer.ID)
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

func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error, logArgs ...any) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: account hibernating", args...)
		writeError(w, http.StatusLocked, "account is hibernating")
	case errors.Is(err, domain.ErrAccountNotFound):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: account not found", args...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: account closed", args...)
		writeError(w, http.StatusConflict, "account is closed")
	case errors.Is(err, domain.ErrInsufficientFunds):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: insufficient funds", args...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: currency mismatch", args...)
		writeError(w, http.StatusUnprocessableEntity, "currency mismatch")
	case errors.Is(err, domain.ErrSameAccount):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: same account", args...)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
	case errors.Is(err, domain.ErrInvalidAmount):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", args...)
		writeError(w, http.StatusBadRequest, "amount must be positive")
	case errors.Is(err, domain.ErrUnknownCurrency):
		args := append([]any{"error", err}, logArgs...)
		s.log.WarnContext(ctx, "transfer rejected: unknown currency", args...)
		writeError(w, http.StatusBadRequest, "unknown currency")
	default:
		args := append([]any{"error", err}, logArgs...)
		s.log.ErrorContext(ctx, "transfer failed", args...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
