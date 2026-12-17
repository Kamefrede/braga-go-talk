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
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency",
			"currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer request uses the same account for both sides",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer request has invalid amount",
			"from-account", req.FromAccount, "to-account", req.ToAccount,
			"amount", req.Amount, "currency", currency)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferAccountError(ctx, w, err, req.FromAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferAccountError(ctx, w, err, req.ToAccount)
		return
	}
	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer account not found",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		case errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer rejected for insufficient funds",
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
		case errors.Is(err, domain.ErrCurrencyMismatch):
			s.log.WarnContext(ctx, "transfer currency does not match account currency",
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusBadRequest, domain.ErrCurrencyMismatch.Error())
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			s.log.WarnContext(ctx, "transfer request is invalid",
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "creating transfer failed",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferAccountError maps a store.Account lookup failure
// (encountered while determining account ownership) to a status code.
func (s *Server) writeTransferAccountError(ctx context.Context, w http.ResponseWriter, err error, accountID string) {
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account is closed", "account-id", accountID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrAccountClosed.Error())
	default:
		if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.WarnContext(ctx, "transfer account is hibernating",
				"account-id", hibernating.AccountID, "error", err)
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		s.log.ErrorContext(ctx, "transfer account lookup failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
