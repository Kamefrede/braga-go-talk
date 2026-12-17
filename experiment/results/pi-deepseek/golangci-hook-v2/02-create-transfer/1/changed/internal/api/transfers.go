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
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer request has invalid amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer request uses the same account twice", "account-id", req.FromAccount)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferAccountError(ctx, w, "source", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferAccountError(ctx, w, "destination", req.ToAccount, err)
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
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferStoreError(ctx, w, transfer, err)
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

func (s *Server) writeTransferAccountError(ctx context.Context, w http.ResponseWriter, side, accountID string, err error) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "side", side, "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account is closed", "side", side, "account-id", accountID)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer account is hibernating",
			"side", side,
			"account-id", accountID,
			"wake-up-fee", hibernating.WakeUpFee.String(),
		)
		writeError(w, http.StatusConflict, "account is hibernating")
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "side", side, "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func (s *Server) writeTransferStoreError(ctx context.Context, w http.ResponseWriter, transfer domain.Transfer, err error) {
	attrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", append(attrs, "error", err)...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account is closed", append(attrs, "error", err)...)
		writeError(w, http.StatusConflict, "account closed")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer has insufficient funds", append(attrs, "error", err)...)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer has currency mismatch", append(attrs, "error", err)...)
		writeError(w, http.StatusBadRequest, "currency mismatch")
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer uses the same account twice", append(attrs, "error", err)...)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer has invalid amount", append(attrs, "error", err)...)
		writeError(w, http.StatusBadRequest, "amount must be positive")
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer has unknown currency", append(attrs, "error", err)...)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "recording transfer failed", append(attrs, "error", err)...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
