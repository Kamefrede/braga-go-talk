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
		writeError(w, http.StatusBadRequest, "invalid JSON request")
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
		s.writeTransferError(ctx, w, err, req.FromAccount, req.ToAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(ctx, w, err, req.FromAccount, req.ToAccount)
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
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err, req.FromAccount, req.ToAccount)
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

func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error, fromAccount, toAccount string) {
	status, message := transferErrorResponse(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "creating transfer failed", "from-account", fromAccount, "to-account", toAccount, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", "from-account", fromAccount, "to-account", toAccount, "error", err)
	}
	writeError(w, status, message)
}

func transferErrorResponse(err error) (int, string) {
	if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, "account hibernating"
	}

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusConflict, "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusBadRequest, "currency mismatch"
	case errors.Is(err, domain.ErrSameAccount):
		return http.StatusBadRequest, "source and destination are the same account"
	case errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, "amount must be positive"
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
