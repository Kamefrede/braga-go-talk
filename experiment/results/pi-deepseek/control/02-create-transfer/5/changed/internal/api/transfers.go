package api

import (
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
		s.log.WarnContext(ctx, "transfer rejected: invalid request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer rejected: missing account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer rejected: unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, err)
		return
	}

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	createdAt := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   createdAt,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(createdAt)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, err)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"inter-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected: account hibernating", "account-id", hibernating.AccountID, "error", err)
		writeError(w, http.StatusConflict, "account is hibernating")
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected: account not found", "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected: account closed", "error", err)
		writeError(w, http.StatusConflict, "account is closed")
	case errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, "transfer rejected: customer not found", "error", err)
		writeError(w, http.StatusNotFound, "customer not found")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected: insufficient funds", "error", err)
		writeError(w, http.StatusConflict, "insufficient funds")
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer rejected: same account", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected: currency mismatch", "error", err)
		writeError(w, http.StatusBadRequest, "currency mismatch")
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer rejected: unknown currency", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
