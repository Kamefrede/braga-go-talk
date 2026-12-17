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
		s.log.WarnContext(ctx, "transfer request body invalid", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer currency invalid", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, ctx, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, ctx, err)
		return
	}

	now := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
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
		s.writeTransferError(w, ctx, err)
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

func (s *Server) writeTransferError(w http.ResponseWriter, ctx context.Context, err error) {
	status := http.StatusInternalServerError
	message := "internal error"

	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		status = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status = http.StatusBadRequest
		message = err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusUnprocessableEntity
		message = err.Error()
	default:
		if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			status = http.StatusConflict
			message = err.Error()
		}
	}

	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", "error", err)
	}
	writeError(w, status, message)
}
