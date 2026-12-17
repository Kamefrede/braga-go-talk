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

// maxTransferBody caps the size of a transfer request body.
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
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer")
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
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	// Look both accounts up first: it tells us whether the transfer crosses
	// customers, and gives precise errors for closed or hibernating accounts.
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

	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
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
		"cross-customer", transfer.Fee != nil,
	}
	if transfer.Fee != nil {
		attrs = append(attrs, "fee", transfer.Fee.Amount, "settles-on", transfer.SettlesOn.Format(time.DateOnly))
	}
	s.log.InfoContext(ctx, "transfer created", attrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps store and domain errors from creating a transfer
// to an HTTP response and logs them.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()

	status, message := http.StatusInternalServerError, "internal error"
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		status = http.StatusConflict
		message = fmt.Sprintf("%s; it can be woken up for %s", hibernating.Error(), hibernating.WakeUpFee)
	} else {
		switch {
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			status = http.StatusBadRequest
		case errors.Is(err, domain.ErrAccountNotFound):
			status = http.StatusNotFound
		case errors.Is(err, domain.ErrAccountClosed):
			status = http.StatusConflict
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
			status = http.StatusUnprocessableEntity
		}
		if status != http.StatusInternalServerError {
			message = err.Error()
		}
	}

	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "status", status, "error", err)
	}
	writeError(w, status, message)
}
