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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "invalid transfer amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.handleTransferError(w, r, "source account unavailable", err)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.handleTransferError(w, r, "destination account unavailable", err)
		return
	}

	id, err := newUUID()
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
	if fromAccount.CustomerID != toAccount.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.handleTransferError(w, r, "applying transfer failed", err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.String(),
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// handleTransferError maps errors returned while validating or applying a
// transfer to an HTTP response and logs the failure.
func (s *Server) handleTransferError(w http.ResponseWriter, r *http.Request, message string, err error) {
	ctx := r.Context()

	var hibernating *domain.AccountHibernatingError
	if errors.As(err, &hibernating) {
		s.log.WarnContext(ctx, message,
			"error", err,
			"account-id", hibernating.AccountID,
			"hibernating-since", hibernating.Since,
			"wake-up-fee", hibernating.WakeUpFee.String(),
		)
		writeError(w, http.StatusLocked, err.Error())
		return
	}

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
	case errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusNotFound, domain.ErrCustomerNotFound.Error())
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusConflict, domain.ErrAccountClosed.Error())
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrUnknownCurrency.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrCurrencyMismatch.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
	default:
		s.log.ErrorContext(ctx, message, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
