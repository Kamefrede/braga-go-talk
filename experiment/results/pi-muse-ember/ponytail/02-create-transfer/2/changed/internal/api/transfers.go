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
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (s *Server) writeTransferError(w http.ResponseWriter, ctx context.Context, err error, fromID, toID string) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "from-account", fromID, "to-account", toID)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account closed", "from-account", fromID, "to-account", toID)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer account hibernating", "from-account", fromID, "to-account", toID, "account-id", hibernating.AccountID)
		writeError(w, http.StatusConflict, "account hibernating")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer insufficient funds", "from-account", fromID, "to-account", toID)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer currency mismatch", "from-account", fromID, "to-account", toID)
		writeError(w, http.StatusUnprocessableEntity, "currency mismatch")
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "invalid transfer", "from-account", fromID, "to-account", toID, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "from-account", fromID, "to-account", toID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.writeTransferError(w, ctx, err, req.FromAccount, req.ToAccount)
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		s.writeTransferError(w, ctx, domain.ErrSameAccount, req.FromAccount, req.ToAccount)
		return
	}
	if req.Amount <= 0 {
		s.writeTransferError(w, ctx, domain.ErrInvalidAmount, req.FromAccount, req.ToAccount)
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, ctx, err, req.FromAccount, req.ToAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, ctx, err, req.FromAccount, req.ToAccount)
		return
	}

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer ID failed", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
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
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, ctx, err, req.FromAccount, req.ToAccount)
		return
	}

	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency, "cross-customer", crossCustomer)
	writeJSON(w, http.StatusCreated, transfer)
}
