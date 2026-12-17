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
		s.writeTransferStoreError(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferStoreError(w, r, req, err)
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
		s.writeTransferStoreError(w, r, req, err)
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

func (s *Server) writeTransferStoreError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	status := http.StatusInternalServerError
	message := "internal error"

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, domain.ErrAccountClosed), errors.As(err, &hibernating):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusUnprocessableEntity
		message = err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		status = http.StatusBadRequest
		message = err.Error()
	}

	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"error", err,
	}
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(r.Context(), "transfer failed", attrs...)
	} else {
		s.log.WarnContext(r.Context(), "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
