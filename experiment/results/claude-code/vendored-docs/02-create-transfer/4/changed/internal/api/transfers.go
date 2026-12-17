package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferRequestBytes bounds the size of a transfer request body.
const maxTransferRequestBytes = 1 << 16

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
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	logAttrs := []any{
		"transfer-from", req.FromAccount,
		"transfer-to", req.ToAccount,
		"amount", req.Amount,
		"currency", currency,
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, err, logAttrs)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, err, logAttrs)
		return
	}

	now := time.Now().UTC()
	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		t.Fee = new(domain.StandardFee(t.Amount))
		t.SettlesOn = new(domain.NextBusinessDay(now))
	}
	logAttrs = append(logAttrs, "transfer-id", t.ID)

	if err := s.store.ApplyTransfer(t); err != nil {
		s.writeTransferError(w, r, err, logAttrs)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		append(logAttrs, "cross-customer", t.Fee != nil)...)
	writeJSON(w, http.StatusCreated, t)
}

// writeTransferError maps store errors to HTTP responses.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error, logAttrs []any) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	var status int
	var message string
	switch {
	case errors.As(err, &hibernating):
		status = http.StatusConflict
		message = fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee)
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, err.Error()
	default:
		s.log.ErrorContext(ctx, "transfer failed", append(logAttrs, "error", err)...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "status", status, "error", err)...)
	writeError(w, status, message)
}
