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
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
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
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}

	// Look both accounts up first: the store reports closed and hibernating
	// accounts precisely here, and we need their owners to work out the fee.
	from, ok := s.lookupTransferAccount(ctx, w, req.FromAccount, "from-account")
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(ctx, w, req.ToAccount, "to-account")
	if !ok {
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

	logAttrs := []any{
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.String(),
	}
	if err := s.store.ApplyTransfer(t); err != nil {
		status, msg := transferErrorStatus(err)
		logAttrs = append(logAttrs, "error", err)
		if status >= http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", logAttrs...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		}
		writeError(w, status, msg)
		return
	}

	if t.Fee != nil {
		logAttrs = append(logAttrs, "fee", t.Fee.String(), "settles-on", t.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, t)
}

// lookupTransferAccount fetches one side of a transfer. On failure it writes
// the error response and returns false.
func (s *Server) lookupTransferAccount(ctx context.Context, w http.ResponseWriter, id, role string) (domain.Account, bool) {
	a, err := s.store.Account(id)
	if err == nil {
		return a, true
	}
	status, msg := transferErrorStatus(err)
	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", role, id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unavailable", role, id, "error", err)
	}
	writeError(w, status, msg)
	return domain.Account{}, false
}

// transferErrorStatus maps store and domain errors to an HTTP status and a
// message that is safe to show the client.
func transferErrorStatus(err error) (int, string) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		return http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee)
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
