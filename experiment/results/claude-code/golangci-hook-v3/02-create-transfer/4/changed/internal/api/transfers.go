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

// maxTransferBody caps the size of a transfer request body.
const maxTransferBody = 1 << 16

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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody)).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer")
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

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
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

	if err := s.store.ApplyTransfer(t); err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.String(),
		"cross-customer", t.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, t)
}

// writeTransferError maps an error from the store to an HTTP response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	logArgs := []any{"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err}

	if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hib.Error(), hib.WakeUpFee))
		return
	}

	var status int
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrAccountClosed):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusUnprocessableEntity
	default:
		s.log.ErrorContext(ctx, "transfer failed", logArgs...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.WarnContext(ctx, "transfer rejected", logArgs...)
	writeError(w, status, err.Error())
}
