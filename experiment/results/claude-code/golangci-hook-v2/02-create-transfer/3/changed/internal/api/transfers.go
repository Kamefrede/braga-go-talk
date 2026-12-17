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

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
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
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	from, ok := s.transferAccount(w, r, "from_account", req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.transferAccount(w, r, "to_account", req.ToAccount)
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
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed",
				"transfer-id", transfer.ID, "from-account", from.ID, "to-account", to.ID, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected",
				"transfer-id", transfer.ID, "from-account", from.ID, "to-account", to.ID,
				"amount", transfer.Amount.Amount, "currency", currency, "error", err)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", from.ID,
		"to-account", to.ID,
		"amount", transfer.Amount.Amount,
		"currency", currency,
		"cross-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// transferAccount looks up one side of a transfer. When the account cannot
// take part in a transfer it writes the error response and returns false.
func (s *Server) transferAccount(w http.ResponseWriter, r *http.Request, field, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	status, message := transferErrorStatus(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unusable", "account-id", id, "field", field, "error", err)
	}
	writeError(w, status, fmt.Sprintf("%s: %s", field, message))
	return domain.Account{}, false
}

// transferErrorStatus maps store errors to an HTTP status and a message that
// is safe to show to the client.
func transferErrorStatus(err error) (int, string) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee)
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, domain.ErrAccountNotFound.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, domain.ErrAccountClosed.Error()
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
