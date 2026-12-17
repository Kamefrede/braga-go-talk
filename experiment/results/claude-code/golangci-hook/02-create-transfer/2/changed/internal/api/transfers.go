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
const maxTransferRequestBytes = 64 << 10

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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "malformed JSON body")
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

	// Look up both accounts to decide whether the transfer crosses customers.
	// This also rejects closed and hibernating accounts with a clear reason.
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.transferFailed(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.transferFailed(w, r, req, err)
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
		fee := domain.StandardFee(t.Amount)
		settlesOn := domain.NextBusinessDay(now)
		t.Fee = &fee
		t.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(t); err != nil {
		s.transferFailed(w, r, req, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
		"cross-customer", t.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, t)
}

// transferFailed maps a store error to an HTTP response and logs it.
func (s *Server) transferFailed(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	status, message := transferErrorStatus(err)
	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"status", status,
		"error", err,
	}
	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}

func transferErrorStatus(err error) (int, string) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee)
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
