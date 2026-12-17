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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	createdAt := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   createdAt,
	}

	// Transfers between different customers carry the standard fee and
	// settle on the next business day; own-account transfers are free and
	// settle immediately (no fee, no settlement date). If either account
	// cannot be looked up here, ApplyTransfer below reports the problem.
	from, fromErr := s.store.Account(req.FromAccount)
	to, toErr := s.store.Account(req.ToAccount)
	if fromErr == nil && toErr == nil && from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(createdAt))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer rejected: account not found",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer rejected: insufficient funds",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrCurrencyMismatch):
			s.log.WarnContext(ctx, "transfer rejected: invalid transfer",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "transfer failed",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount,
		"amount", req.Amount, "currency", currency)
	writeJSON(w, http.StatusCreated, transfer)
}
