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

// maxTransferRequestBytes caps the size of a transfer request body.
const maxTransferRequestBytes = 1 << 20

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
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "request body must be a single JSON transfer request")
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
		s.writeAccountError(w, r, req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeAccountError(w, r, req.ToAccount, err)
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
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	logAttrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		var (
			status  int
			message string
		)
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			// An account was closed or put to sleep since we looked it up.
			status, message = http.StatusConflict, "account is not available for transfers"
		case errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, "insufficient funds"
		case errors.Is(err, domain.ErrCurrencyMismatch):
			status, message = http.StatusUnprocessableEntity, "currency does not match both accounts"
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			status, message = http.StatusBadRequest, err.Error()
		default:
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		writeError(w, status, message)
		return
	}

	if transfer.Fee != nil {
		logAttrs = append(logAttrs, "fee", transfer.Fee.Amount, "settles-on", transfer.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// decodeTransferRequest reads exactly one JSON object from the request body.
func decodeTransferRequest(w http.ResponseWriter, r *http.Request) (transferRequest, error) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	var req transferRequest
	if err := dec.Decode(&req); err != nil {
		return transferRequest{}, err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("unexpected data after JSON object")
		}
		return transferRequest{}, err
	}
	return req, nil
}

// writeAccountError responds to a failed lookup of an account taking part in
// a transfer.
func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer names unknown account", "account-id", accountID)
		writeError(w, http.StatusNotFound, fmt.Sprintf("account %s not found", accountID))
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer names closed account", "account-id", accountID)
		writeError(w, http.StatusConflict, fmt.Sprintf("account %s is closed", accountID))
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer names hibernating account", "account-id", accountID)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee))
	default:
		s.log.ErrorContext(ctx, "looking up account failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
