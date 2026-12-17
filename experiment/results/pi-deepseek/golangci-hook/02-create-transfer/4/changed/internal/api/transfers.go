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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(ctx, w, "source account unavailable", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, "destination account unavailable", req.ToAccount, err)
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, "transfer failed", transfer.ID, err)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, msg, ref string, err error) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, msg, "account-id", ref, "error", err)
		writeError(w, http.StatusLocked, err.Error())
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, msg, "account-id", ref, "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, msg, "account-id", ref, "error", err)
		writeError(w, http.StatusConflict, "account closed")
	case errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, msg, "account-id", ref, "error", err)
		writeError(w, http.StatusNotFound, "customer not found")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, msg, "transfer-id", ref, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, msg, "transfer-id", ref, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "currency mismatch")
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, msg, "transfer-id", ref, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, msg, "transfer-id", ref, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, msg, "transfer-id", ref, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, msg, "reference", ref, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
