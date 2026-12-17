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
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "missing transfer account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency")
		writeError(w, http.StatusBadRequest, "unknown currency")
		return
	}
	reject := func(err error) {
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
		var status int
		message := err.Error()
		switch {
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
			s.log.ErrorContext(ctx, "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		s.log.WarnContext(ctx, "transfer rejected", "reason", message)
		writeError(w, status, message)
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
	tr := domain.Transfer{
		ID:          uuid.NewV4().String(),
		FromAccount: from.ID, ToAccount: to.ID,
		Amount: domain.Money{Amount: req.Amount, Currency: currency},
		Memo:   req.Memo, CreatedAt: time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		tr.Fee = new(domain.StandardFee(tr.Amount))
		tr.SettlesOn = new(domain.NextBusinessDay(tr.CreatedAt))
	}
	if err := s.store.ApplyTransfer(tr); err != nil {
		reject(err)
		return
	}
	s.log.InfoContext(ctx, "transfer created", "transfer-id", tr.ID)
	writeJSON(w, http.StatusCreated, tr)
}
