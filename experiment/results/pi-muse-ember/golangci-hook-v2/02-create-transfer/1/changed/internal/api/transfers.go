package api

import (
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
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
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

	// Transfers between different customers carry the standard fee and
	// settle on the next business day; transfers between accounts of the
	// same customer are free and settle immediately. Looking the accounts
	// up only decides the fee: ApplyTransfer below remains authoritative
	// and reports unknown, closed or hibernating accounts itself.
	if from, err := s.store.Account(req.FromAccount); err == nil {
		if to, err := s.store.Account(req.ToAccount); err == nil && from.CustomerID != to.CustomerID {
			transfer.Fee = new(domain.StandardFee(amount))
			transfer.SettlesOn = new(domain.NextBusinessDay(now))
		}
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer rejected: account not found",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer rejected: insufficient funds",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
		case errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch):
			s.log.WarnContext(ctx, "transfer rejected: invalid transfer",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "transfer failed",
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
