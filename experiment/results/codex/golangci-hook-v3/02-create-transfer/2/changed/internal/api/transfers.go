package api

import (
	"encoding/json"
	"errors"
	"grumblewick/internal/domain"
	"io"
	"net/http"
	"time"
	"uuid"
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
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		s.log.WarnContext(ctx, "invalid transfer JSON")
		writeError(w, http.StatusBadRequest, "invalid transfer JSON")
		return
	}
	transfer, err := s.createTransfer(req)
	if err != nil {
		var status int
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status = http.StatusNotFound
		case hibernating, errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
			status = http.StatusConflict
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrUnknownCurrency), errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			status = http.StatusBadRequest
		default:
			s.log.ErrorContext(ctx, "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		s.log.WarnContext(ctx, "transfer rejected", "status", status, "error", err)
		writeError(w, status, err.Error())
		return
	}
	s.log.InfoContext(ctx, "transfer recorded", "transfer-id", transfer.ID)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) createTransfer(req transferRequest) (domain.Transfer, error) {
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		return domain.Transfer{}, err
	}
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		return domain.Transfer{}, err
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		return domain.Transfer{}, err
	}
	t := domain.Transfer{
		ID: uuid.NewV4().String(), CreatedAt: time.Now().UTC(),
		FromAccount: from.ID, ToAccount: to.ID,
		Amount: domain.Money{Amount: req.Amount, Currency: currency}, Memo: req.Memo,
	}
	if from.CustomerID != to.CustomerID {
		t.Fee = new(domain.StandardFee(t.Amount))
		t.SettlesOn = new(domain.NextBusinessDay(t.CreatedAt))
	}
	return t, s.store.ApplyTransfer(t)
}
