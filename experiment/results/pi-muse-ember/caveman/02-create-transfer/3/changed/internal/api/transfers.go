package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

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

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.NewString(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}

	// Transfers between different customers carry the standard fee and
	// settle on the next business day. If either account cannot be fetched,
	// ApplyTransfer below reports the error, so the fee decision is moot.
	if from, err := s.store.Account(req.FromAccount); err == nil {
		if to, err := s.store.Account(req.ToAccount); err == nil && from.CustomerID != to.CustomerID {
			fee := domain.StandardFee(amount)
			settlesOn := domain.NextBusinessDay(now)
			transfer.Fee = &fee
			transfer.SettlesOn = &settlesOn
		}
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer failed: account not found",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch),
			errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer rejected",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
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
		"amount", amount.Amount,
		"currency", amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}
