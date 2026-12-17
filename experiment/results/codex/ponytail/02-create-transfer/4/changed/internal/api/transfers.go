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
		writeError(w, http.StatusBadRequest, domain.ErrUnknownCurrency.Error())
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
	tr := domain.Transfer{
		ID:          uuid.NewV4().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		tr.Fee = new(domain.StandardFee(tr.Amount))
		tr.SettlesOn = new(domain.NextBusinessDay(tr.CreatedAt))
	}
	if err := s.store.ApplyTransfer(tr); err != nil {
		s.transferError(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "transfer recorded", "transfer-id", tr.ID)
	writeJSON(w, http.StatusCreated, tr)
}

func (s *Server) transferError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusBadRequest
	message := err.Error()
	if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		status = http.StatusConflict
		message = "account hibernating"
	} else {
		switch err {
		case domain.ErrAccountNotFound:
			status = http.StatusNotFound
		case domain.ErrAccountClosed, domain.ErrInsufficientFunds:
			status = http.StatusConflict
		case domain.ErrSameAccount, domain.ErrInvalidAmount, domain.ErrCurrencyMismatch:
		default:
			s.log.ErrorContext(r.Context(), "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}
	s.log.WarnContext(r.Context(), "transfer rejected", "reason", message)
	writeError(w, status, message)
}
