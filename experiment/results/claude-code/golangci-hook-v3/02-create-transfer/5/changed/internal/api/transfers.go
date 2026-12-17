package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBody caps the size of a transfer request body.
const maxTransferBody = 1 << 16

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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request rejected", "reason", "malformed body", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Transfers between a customer's own accounts are free and settle
	// immediately; anything else pays the standard fee and settles on the
	// next business day.
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req, err)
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

// writeTransferError maps a store error for a transfer to an HTTP response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	status, message := http.StatusInternalServerError, "internal error"

	if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		status = http.StatusConflict
		message = fmt.Sprintf("%s; it can be woken up for %s", hib.Error(), hib.WakeUpFee)
	} else {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status, message = http.StatusNotFound, "account not found"
		case errors.Is(err, domain.ErrAccountClosed):
			status, message = http.StatusConflict, "account closed"
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, err.Error()
		}
	}

	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"status", status,
		"error", err,
	}
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
