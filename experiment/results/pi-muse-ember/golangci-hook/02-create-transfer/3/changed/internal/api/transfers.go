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
		s.log.WarnContext(ctx, "transfer requested in unknown currency",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"currency", req.Currency,
			"error", err,
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.log.WarnContext(ctx, "transfer source account unavailable",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"error", err,
		)
		s.writeTransferError(ctx, w, err)
		return
	}

	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.log.WarnContext(ctx, "transfer destination account unavailable",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"error", err,
		)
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
	// Transfers between accounts of the same customer are free and settle
	// immediately, so Fee and SettlesOn stay unset. Transfers to another
	// customer's account carry the standard fee and settle next business day.
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.log.WarnContext(ctx, "transfer could not be applied",
			"transfer-id", transfer.ID,
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"amount", req.Amount,
			"currency", currency,
			"error", err,
		)
		s.writeTransferError(ctx, w, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", currency,
		"same-customer", from.CustomerID == to.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps store/domain errors to HTTP status codes. Client
// errors are logged at warn level by callers; unexpected errors at error
// level here.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer account is hibernating",
			"account-id", hibernating.AccountID,
			"hibernating-since", hibernating.Since,
			"error", err,
		)
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		writeError(w, http.StatusConflict, "account closed")
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrUnknownCurrency):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
