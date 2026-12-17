package api

import (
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
	var req transferRequest
	dec := json.NewDecoder(r.Body)
	if dec.Decode(&req) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		s.log.WarnContext(ctx, "invalid transfer JSON")
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "missing transfer account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.transferError(w, r, err)
		return
	}
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.transferError(w, r, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.transferError(w, r, err)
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
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.transferError(w, r, err)
		return
	}
	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) transferError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusBadRequest
	message := err.Error()
	_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
	switch {
	case errors.Is(err, domain.ErrUnknownCurrency):
		message = domain.ErrUnknownCurrency.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
	case hibernating:
		status = http.StatusConflict
		message = "account hibernating"
	case errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
	default:
		s.log.ErrorContext(r.Context(), "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.WarnContext(r.Context(), "transfer rejected", "reason", message)
	writeError(w, status, message)
}
