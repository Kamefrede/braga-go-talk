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
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	ctx := r.Context()
	var req transferRequest
	dec := json.NewDecoder(r.Body)
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON")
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
	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		t.Fee = new(domain.StandardFee(t.Amount))
		t.SettlesOn = new(domain.NextBusinessDay(t.CreatedAt))
	}
	if err := s.store.ApplyTransfer(t); err != nil {
		s.transferError(w, r, err)
		return
	}
	s.log.InfoContext(ctx, "transfer recorded", "transfer-id", t.ID, "from-account", from.ID, "to-account", to.ID)
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) transferError(w http.ResponseWriter, r *http.Request, err error) {
	var status int
	message := err.Error()
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusConflict
	default:
		if _, ok := errors.AsType[*domain.AccountHibernatingError](err); !ok {
			s.log.ErrorContext(r.Context(), "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		status = http.StatusConflict
		message = "account is hibernating"
	}
	s.log.WarnContext(r.Context(), "transfer rejected", "error", err)
	writeError(w, status, message)
}
