package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	// Validate in the same order ApplyTransfer does, so these errors are
	// not masked by the account lookups needed below.
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", domain.ErrSameAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if amount.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount.Amount, "currency", amount.Currency, "error", domain.ErrInvalidAmount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, err, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, err, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}

	id, err := newTransferID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer ID failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Only transfers between different customers attract a fee and
	// deferred settlement; same-customer transfers are free and immediate.
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, err,
			"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", amount.Amount,
		"currency", amount.Currency,
		"cross-customer", crossCustomer,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps a store error to a status code and logs it.
// Validation failures are 400, unknown accounts 404, and failures caused
// by the current state of an account or the funds available 422.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error, args ...any) {
	ctx := r.Context()
	logArgs := append([]any{"error", err}, args...)

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrAccountClosed),
		errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected", logArgs...)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", logArgs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// newTransferID returns a random RFC 4122 version 4 UUID, suitable for
// customers to quote when a transfer needs to be traced.
func newTransferID() (string, error) {
	var id [16]byte
	if _, err := io.ReadFull(rand.Reader, id[:]); err != nil {
		return "", err
	}
	// Set the version (4) and variant (10xx) bits.
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
}
