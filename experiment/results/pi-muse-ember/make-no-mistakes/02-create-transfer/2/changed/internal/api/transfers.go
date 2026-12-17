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

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx (RFC 4122)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// writeTransferError maps a domain/store error to an HTTP status code,
// logs it, and writes the error response.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal error"

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, err.Error()
	}

	if status >= 500 {
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", "error", err, "status", status)
	}
	writeError(w, status, message)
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

	if req.FromAccount == "" {
		s.log.WarnContext(ctx, "transfer missing source account")
		writeError(w, http.StatusBadRequest, "from_account is required")
		return
	}
	if req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer missing destination account", "from-account", req.FromAccount)
		writeError(w, http.StatusBadRequest, "to_account is required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer with invalid amount",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"amount", req.Amount,
		)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"currency", req.Currency,
			"error", err,
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer to same account", "from-account", req.FromAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}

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

	now := time.Now().UTC()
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

	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}

	// Transfers between a customer's own accounts are free and settle
	// immediately. Transfers to another customer incur the standard fee
	// and settle on the next business day.
	if fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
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
		"currency", transfer.Amount.Currency,
		"same-customer", fromAccount.CustomerID == toAccount.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}
