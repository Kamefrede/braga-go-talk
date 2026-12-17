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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
		)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request with unknown currency",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"currency", req.Currency,
			"error", err,
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, err, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, err, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"error", err,
		)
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

	// Transfers between accounts of the same customer are free and settle
	// immediately; transfers to a different customer carry the standard
	// fee and settle on the next business day.
	if fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, err,
			"transfer-id", transfer.ID,
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
		)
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

// writeTransferError maps domain/store errors to HTTP status codes and logs
// the failure: warnings for client errors and errors for internal ones.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error, attrs ...any) {
	ctx := r.Context()
	attrs = append(attrs, "error", err)

	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer failed: account not found", attrs...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.As(err, &hibernatingErr):
		s.log.WarnContext(ctx, "transfer failed: account hibernating", attrs...)
		writeError(w, http.StatusUnprocessableEntity, hibernatingErr.Error())
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer failed: account closed", attrs...)
		writeError(w, http.StatusUnprocessableEntity, "account closed")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer failed: insufficient funds", attrs...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer failed: invalid transfer", attrs...)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// newUUID returns a random (version 4) UUID in its canonical string form.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generating uuid: %w", err)
	}
	// Set the version (4) and variant (10xx) bits required by RFC 4122.
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
