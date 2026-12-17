package api

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferRequestBytes bounds the size of a transfer request body.
const maxTransferRequestBytes = 1 << 16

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
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes), &req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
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
		s.writeAccountError(w, r, "from_account", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeAccountError(w, r, "to_account", req.ToAccount, err)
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
	// immediately; everything else pays the standard fee and settles on the
	// next business day.
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	logAttrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := http.StatusInternalServerError, "internal error"
		switch {
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrAccountNotFound):
			// An account was closed or put to sleep since we looked it up.
			status, message = http.StatusNotFound, "account not found or no longer active"
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, err.Error()
		}
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		append(logAttrs, "cross-customer", transfer.Fee != nil)...)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeAccountError responds to a failed lookup of one of a transfer's
// accounts. field names the request field the account came from.
func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, field, accountID string, err error) {
	ctx := r.Context()
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer rejected: account hibernating", "field", field, "account-id", accountID)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s: %s; waking it up costs %s",
			field, hibernating.Error(), hibernating.WakeUpFee))
		return
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected: account not found", "field", field, "account-id", accountID)
		writeError(w, http.StatusNotFound, field+": account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected: account closed", "field", field, "account-id", accountID)
		writeError(w, http.StatusConflict, field+": account closed")
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "field", field, "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
