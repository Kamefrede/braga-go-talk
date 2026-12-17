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

// newUUID returns a random (version 4) UUID in canonical
// 8-4-4-4-12 hexadecimal form. Randomness comes from crypto/rand.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// mapStoreError converts a domain/store error to a sensible HTTP status
// and client-facing message.
func mapStoreError(err error) (int, string) {
	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound),
		errors.Is(err, domain.ErrCustomerNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrAccountClosed):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.As(err, &hibernatingErr):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "create transfer requested with invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "create transfer requested without both accounts",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "create transfer requested with unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount,
			"currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "create transfer requested with non-positive amount",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "create transfer requested within same account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	// Look up both accounts to decide whether this is an own-account
	// transfer (free, immediate) or a payment to another customer
	// (standard fee, settles on the next business day).
	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		status, message := mapStoreError(err)
		if status >= 500 {
			s.log.ErrorContext(ctx, "looking up source account failed",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "source account cannot be used for transfer",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		status, message := mapStoreError(err)
		if status >= 500 {
			s.log.ErrorContext(ctx, "looking up destination account failed",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "destination account cannot be used for transfer",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
		return
	}

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer ID failed",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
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
	if fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := mapStoreError(err)
		if status >= 500 {
			s.log.ErrorContext(ctx, "applying transfer failed",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected by store",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", currency, "error", err)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", req.FromAccount, "to-account", req.ToAccount,
		"amount", req.Amount, "currency", currency,
		"same-customer", transfer.Fee == nil)
	writeJSON(w, http.StatusCreated, transfer)
}
