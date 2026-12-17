package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBodyBytes bounds the size of a transfer request body.
const maxTransferBodyBytes = 64 << 10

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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		s.log.WarnContext(ctx, "transfer request body has trailing data")
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON object")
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

	from, ok := s.lookupTransferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, req.ToAccount)
	if !ok {
		return
	}

	transfer := domain.Transfer{
		ID:          uuid.New().String(),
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
		status, message := transferErrorStatus(err)
		attrs := []any{
			"transfer-id", transfer.ID,
			"from-account-id", transfer.FromAccount,
			"to-account-id", transfer.ToAccount,
			"amount", transfer.Amount.Amount,
			"currency", transfer.Amount.Currency,
			"error", err,
		}
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed", attrs...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", attrs...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account-id", transfer.FromAccount,
		"to-account-id", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// lookupTransferAccount fetches an account taking part in a transfer. If it
// cannot be used, it writes the error response and reports false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	status, message := transferErrorStatus(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unavailable", "account-id", id, "error", err)
	}
	writeError(w, status, message)
	return domain.Account{}, false
}

// transferErrorStatus maps a store error to an HTTP status and a message
// that is safe to show to the client.
func transferErrorStatus(err error) (int, string) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		return http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s",
			hibernating.Error(), hibernating.WakeUpFee)
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
