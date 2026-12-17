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

// newUUID returns a random (version 4) UUID. Generating it from
// crypto/rand makes collisions vanishingly unlikely, which matters
// because customers quote this ID to support.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	// Set the version (4) and variant (RFC 4122) bits so this is a
	// proper UUID rather than merely UUID-shaped.
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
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

	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency",
			"currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	now := time.Now().UTC()

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}

	// Transfers between a customer's own accounts are free and settle
	// immediately. Only look the accounts up to decide that; if either
	// lookup fails, ApplyTransfer below remains authoritative and will
	// report the problem (e.g. account not found).
	fromAccount, fromErr := s.store.Account(req.FromAccount)
	toAccount, toErr := s.store.Account(req.ToAccount)
	if fromErr == nil && toErr == nil && fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		var hibernating *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
			s.log.WarnContext(ctx, "transfer referenced unknown account",
				"transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed), errors.As(err, &hibernating):
			s.log.WarnContext(ctx, "transfer referenced unavailable account",
				"transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer failed for insufficient funds",
				"transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
		case errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrUnknownCurrency),
			errors.Is(err, domain.ErrCurrencyMismatch):
			s.log.WarnContext(ctx, "transfer request invalid",
				"transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "applying transfer failed",
				"transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"same-customer", transfer.Fee == nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}
