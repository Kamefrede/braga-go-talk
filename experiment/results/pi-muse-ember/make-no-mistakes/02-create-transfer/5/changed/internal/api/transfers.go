package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"grumblewick/internal/domain"
)

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error, attrs ...any) {
	logAttrs := append([]any{}, attrs...)
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected: account is hibernating", append([]any{"hibernating-since", hibernating.Since, "wake-up-fee", hibernating.WakeUpFee, "error", err}, logAttrs...)...)
		writeError(w, http.StatusUnprocessableEntity, "account is hibernating")
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected: account not found", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected: account is closed", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusUnprocessableEntity, "account is closed")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected: insufficient funds", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected: currency mismatch", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusBadRequest, "currency mismatch")
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer rejected: same account", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusBadRequest, "amount must be positive")
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer rejected: unknown currency", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusBadRequest, "unknown currency")
	default:
		s.log.ErrorContext(ctx, "transfer failed", append([]any{"error", err}, logAttrs...)...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, "unknown currency")
		return
	}
	attrs := []any{"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", append([]any{"error", domain.ErrInvalidAmount}, attrs...)...)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer rejected: same account", append([]any{"error", domain.ErrSameAccount}, attrs...)...)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
		return
	}
	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, "account-id", req.FromAccount)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, "account-id", req.ToAccount)
		return
	}
	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "transfer id generation failed", append([]any{"error", err}, attrs...)...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	now := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID:          id,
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
		attrs = append(attrs, "fee", fee, "settles-on", settlesOn.Format(time.DateOnly))
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err, attrs...)
		return
	}
	s.log.InfoContext(ctx, "transfer created", append([]any{"transfer-id", transfer.ID}, attrs...)...)
	writeJSON(w, http.StatusCreated, transfer)
}
