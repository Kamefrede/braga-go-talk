package api

import (
	"encoding/json/v2"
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
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer JSON")
		writeError(w, http.StatusBadRequest, "invalid transfer JSON")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown currency")
		return
	}

	reject := func(err error) {
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
		var status int
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status = http.StatusNotFound
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
			status = http.StatusBadRequest
		case hibernating, errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
			status = http.StatusConflict
		default:
			s.log.ErrorContext(ctx, "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		s.log.WarnContext(ctx, "transfer rejected", "error", err)
		writeError(w, status, err.Error())
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		reject(err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		reject(err)
		return
	}

	transfer := domain.Transfer{
		ID:          uuid.NewV4().String(),
		FromAccount: from.ID, ToAccount: to.ID,
		Amount: domain.Money{Amount: req.Amount, Currency: currency},
		Memo:   req.Memo, CreatedAt: time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		reject(err)
		return
	}
	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID)
	writeJSON(w, http.StatusCreated, transfer)
}
