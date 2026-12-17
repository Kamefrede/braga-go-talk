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

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer rejected: invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer rejected: unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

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

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "transfer failed: generating ID", "error", err)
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
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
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
		"same-customer", from.CustomerID == to.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps store/domain errors to status codes: missing
// accounts/customers are 404, validation and business-rule failures are
// 400, and anything unexpected is a logged 500.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error, req transferRequest) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected: account hibernating",
			"from-account", req.FromAccount, "to-account", req.ToAccount,
			"account-id", hibernating.AccountID, "hibernating-since", hibernating.Since, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, "transfer rejected: not found",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrAccountClosed),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
