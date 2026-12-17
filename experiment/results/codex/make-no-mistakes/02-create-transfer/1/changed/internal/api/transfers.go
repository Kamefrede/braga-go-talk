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
	if dec.Decode(&req) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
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
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(transfer.CreatedAt)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.transferError(w, r, err)
		return
	}
	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID, "from-account", from.ID, "to-account", to.ID)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) transferError(w http.ResponseWriter, r *http.Request, err error) {
	var status int
	var dormant *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrAccountClosed), errors.As(err, &dormant):
		status = http.StatusConflict
	default:
		s.log.ErrorContext(r.Context(), "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.WarnContext(r.Context(), "transfer rejected", "error", err)
	writeError(w, status, err.Error())
}
