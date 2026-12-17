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
		s.log.WarnContext(ctx, "decoding transfer request failed", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer requested with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferStoreError(ctx, w, err, "from-account", req.FromAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferStoreError(ctx, w, err, "to-account", req.ToAccount)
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
		s.writeTransferStoreError(ctx, w, err, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.String(),
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferStoreError(ctx context.Context, w http.ResponseWriter, err error, attrs ...any) {
	status := http.StatusInternalServerError
	message := "internal error"
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, err.Error()
	case errors.As(err, &hibernating):
		status, message = http.StatusLocked, err.Error()
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, err.Error()
	}

	attrs = append(attrs, "error", err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "recording transfer failed", attrs...)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
