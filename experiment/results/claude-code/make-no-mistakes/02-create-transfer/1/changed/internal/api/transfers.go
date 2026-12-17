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
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		s.log.InfoContext(ctx, "transfer request rejected", "reason", "malformed json", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer request")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		s.log.InfoContext(ctx, "transfer request rejected", "reason", "trailing data")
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

	// The accounts' owners decide whether the transfer carries a fee.
	from, ok := s.lookupTransferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, req.ToAccount)
	if !ok {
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
		"from-account-id", transfer.FromAccount,
		"to-account-id", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	}
	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "reason", err.Error())...)
		}
		writeError(w, status, message)
		return
	}

	if transfer.Fee != nil {
		logAttrs = append(logAttrs, "fee", transfer.Fee.Amount, "settles-on", transfer.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// lookupTransferAccount fetches an account taking part in a transfer. If the
// account cannot be used it writes the error response and reports false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected", "account-id", id, "reason", err.Error())
		writeError(w, http.StatusNotFound, "account "+id+" not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected", "account-id", id, "reason", err.Error())
		writeError(w, http.StatusConflict, "account "+id+" is closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected", "account-id", id, "reason", "account hibernating")
		writeError(w, http.StatusConflict, "account "+id+" is hibernating")
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
	return domain.Account{}, false
}

// transferErrorStatus maps an error from store.ApplyTransfer to a response.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		// The accounts were usable a moment ago; one has since changed status.
		return http.StatusConflict, "an account is no longer available for transfers"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusUnprocessableEntity, "both accounts must hold the transfer currency"
	case errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
