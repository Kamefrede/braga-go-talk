package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"grumblewick/internal/domain"
)

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

// newUUID returns a random (version 4) UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// transferErrorStatus maps a store/domain error to an HTTP status code and
// a safe client-facing message.
func transferErrorStatus(err error) (int, string) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, err.Error()
	case errors.As(err, &hibernating):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// writeTransferError logs err at the right level and responds.
	writeTransferError := func(err error, attrs ...any) {
		status, message := transferErrorStatus(err)
		logAttrs := append([]any{}, attrs...)
		logAttrs = append(logAttrs, "error", err)
		if status >= 500 {
			s.log.ErrorContext(ctx, "transfer failed", logAttrs...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		}
		writeError(w, status, message)
	}

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer rejected: invalid request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeTransferError(err, attrs...)
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer rejected: missing account", attrs...)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeTransferError(domain.ErrSameAccount, attrs...)
		return
	}
	if req.Amount <= 0 {
		writeTransferError(domain.ErrInvalidAmount, attrs...)
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		writeTransferError(err, attrs...)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		writeTransferError(err, attrs...)
		return
	}

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	now := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Same-customer transfers are free and settle immediately: leave
	// Fee and SettlesOn nil. Other transfers pay the standard fee and
	// settle on the next business day.
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
	}

	logAttrs := append([]any{}, attrs...)
	logAttrs = append(logAttrs, "transfer-id", transfer.ID)

	if err := s.store.ApplyTransfer(transfer); err != nil {
		writeTransferError(err, logAttrs...)
		return
	}

	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, transfer)
}
