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

// newTransferID returns a random (version 4) UUID.
func newTransferID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request was not valid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request had unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// writeStoreError maps domain/store errors to HTTP statuses. Unknown
	// accounts are 404; every other recognised domain error is a bad
	// request attributable to this transfer, not a server fault.
	writeStoreError := func(err error) {
		var hibernating *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer account not found", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.As(err, &hibernating),
			errors.Is(err, domain.ErrAccountClosed),
			errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch),
			errors.Is(err, domain.ErrInsufficientFunds),
			errors.Is(err, domain.ErrUnknownCurrency):
			s.log.WarnContext(ctx, "transfer rejected", "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "transfer failed", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		writeStoreError(err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		writeStoreError(err)
		return
	}

	id, err := newTransferID()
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
	// Between different customers the fee applies and settlement is the
	// next business day; within one customer it is free and immediate,
	// so Fee and SettlesOn stay nil.
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		writeStoreError(err)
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
