package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req transferRequest
	dec := json.NewDecoder(r.Body)
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		s.log.WarnContext(ctx, "invalid transfer JSON")
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, domain.ErrUnknownCurrency.Error())
		return
	}
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.transferError(ctx, w, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.transferError(ctx, w, err)
		return
	}
	transfer := domain.Transfer{
		ID:          uuid.NewV4().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		settlement := domain.NextBusinessDay(transfer.CreatedAt)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlement
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.transferError(ctx, w, err)
		return
	}
	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) transferError(ctx context.Context, w http.ResponseWriter, err error) {
	var status int
	_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
	message := err.Error()
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrAccountClosed):
		status = http.StatusConflict
	case hibernating:
		status = http.StatusConflict
		message = "account hibernating"
	default:
		s.log.ErrorContext(ctx, "creating transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.WarnContext(ctx, "transfer rejected", "reason", message)
	writeError(w, status, message)
}
