package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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

	req, err := decodeTransferRequest(w, r)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer rejected", "reason", "unknown currency", "currency", req.Currency)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	switch {
	case req.FromAccount == "" || req.ToAccount == "":
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	case req.FromAccount == req.ToAccount:
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	case req.Amount <= 0:
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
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
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	attrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", crossCustomer,
	}
	if crossCustomer {
		attrs = append(attrs,
			"fee", transfer.Fee.Amount,
			"settles-on", transfer.SettlesOn.Format(time.DateOnly),
		)
	}
	s.log.InfoContext(ctx, "transfer created", attrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// decodeTransferRequest reads exactly one JSON object from the request body
// and rejects unknown fields, so a misspelt field is not silently ignored.
func decodeTransferRequest(w http.ResponseWriter, r *http.Request) (transferRequest, error) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBodyBytes))
	dec.DisallowUnknownFields()

	var req transferRequest
	if err := dec.Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			return req, err
		case errors.Is(err, io.EOF):
			return req, errors.New("request body is empty")
		}
		return req, fmt.Errorf("invalid JSON body: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return req, err
		}
		return req, errors.New("request body must contain a single JSON object")
	}
	req.FromAccount = strings.TrimSpace(req.FromAccount)
	req.ToAccount = strings.TrimSpace(req.ToAccount)
	return req, nil
}

// writeTransferError maps errors from looking up accounts and applying a
// transfer to a response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	logAttrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"error", err,
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee))
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		writeError(w, http.StatusConflict, "account closed")
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", logAttrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
