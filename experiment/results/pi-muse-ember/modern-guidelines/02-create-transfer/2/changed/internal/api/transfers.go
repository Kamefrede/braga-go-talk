package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBodyBytes bounds a create-transfer request body.
const maxTransferBodyBytes = 1 << 20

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

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.log.WarnContext(ctx, "transfer creation requires POST", "method", r.Method)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			s.log.WarnContext(ctx, "transfer request body too large", "error", err)
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			s.log.WarnContext(ctx, "transfer request body too large", "error", err)
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		s.log.WarnContext(ctx, "transfer request has trailing data", "error", err)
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
		s.log.WarnContext(ctx, "transfer request has unknown currency",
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
		s.log.WarnContext(ctx, "transfer source account unavailable",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"error", err,
		)
		s.writeTransferError(ctx, w, err)
		return
	}

	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.log.WarnContext(ctx, "transfer destination account unavailable",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"error", err,
		)
		s.writeTransferError(ctx, w, err)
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

	// Transfers between a customer's own accounts are free and settle
	// immediately; transfers to another customer attract the standard
	// fee and settle on the next business day.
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
		"currency", transfer.Amount.Currency,
		"same-customer", fromAccount.CustomerID == toAccount.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps domain/store errors to HTTP status codes.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer account is hibernating",
			"account-id", hibernating.AccountID,
			"hibernating-since", hibernating.Since,
			"wake-up-fee", hibernating.WakeUpFee,
			"error", err,
		)
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account is closed", "error", err)
		writeError(w, http.StatusConflict, domain.ErrAccountClosed.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected for insufficient funds", "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected for invalid amount", "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer rejected for same account", "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected for currency mismatch", "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrCurrencyMismatch.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer rejected for unknown currency", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
