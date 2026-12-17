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

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody))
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
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Look up both accounts to learn their owners. This also reports closed
	// and hibernating accounts more precisely than ApplyTransfer does.
	from, ok := s.transferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.transferAccount(w, r, req.ToAccount)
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

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		logAttrs := []any{
			"transfer-id", transfer.ID,
			"from-account", transfer.FromAccount,
			"to-account", transfer.ToAccount,
			"status", status,
			"error", err,
		}
		if status >= http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "transfer failed", logAttrs...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", logAttrs...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// transferAccount fetches an account taking part in a transfer. If the
// account cannot be used it writes the error response and returns false.
func (s *Server) transferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer touches hibernating account", "account-id", id, "error", err)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", err, hibernating.WakeUpFee))
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer touches closed account", "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf("account %s is closed", id))
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer touches unknown account", "account-id", id)
		writeError(w, http.StatusNotFound, fmt.Sprintf("account %s not found", id))
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
	return domain.Account{}, false
}

// transferErrorStatus maps an ApplyTransfer error to an HTTP status and a
// message that is safe to show to the client.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
