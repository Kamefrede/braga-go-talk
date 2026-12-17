package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBody bounds the size of a transfer request body.
const maxTransferBody = 64 << 10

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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody)).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.transferFailed(ctx, w, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.transferFailed(ctx, w, req, err)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(t.CreatedAt)
		t.Fee = &fee
		t.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(t); err != nil {
		s.transferFailed(ctx, w, req, err)
		return
	}

	attrs := []any{
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
		"cross-customer", t.Fee != nil,
	}
	if t.Fee != nil {
		attrs = append(attrs, "fee", t.Fee.Amount, "settles-on", t.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", attrs...)
	writeJSON(w, http.StatusCreated, t)
}

// transferFailed maps an error from the store to a response and logs it.
func (s *Server) transferFailed(ctx context.Context, w http.ResponseWriter, req transferRequest, err error) {
	logAttrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"error", err,
	}

	var hibernating *domain.AccountHibernatingError
	var status int
	var message string
	switch {
	case errors.As(err, &hibernating):
		status = http.StatusConflict
		message = fmt.Sprintf("account %s is hibernating; waking it up costs %s", hibernating.AccountID, hibernating.WakeUpFee)
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, "transfer currency does not match both accounts"
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		status, message = http.StatusBadRequest, err.Error()
	default:
		s.log.ErrorContext(ctx, "transfer failed", logAttrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "status", status)...)
	writeError(w, status, message)
}
