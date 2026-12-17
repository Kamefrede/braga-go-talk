package api

import (
	"context"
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

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, ctx, "loading source account failed", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, ctx, "loading destination account failed", req.ToAccount, err)
		return
	}

	id, err := newTransferID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer ID failed", "error", err)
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
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, ctx, "applying transfer failed", transfer.ID, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// newTransferID returns a random RFC 4122 version 4 UUID.
func newTransferID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (s *Server) writeTransferError(w http.ResponseWriter, ctx context.Context, message, id string, err error) {
	status := http.StatusInternalServerError
	response := "internal error"

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
		response = "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status = http.StatusConflict
		response = "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusUnprocessableEntity
		response = "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
		response = "currency mismatch"
	case errors.Is(err, domain.ErrSameAccount):
		status = http.StatusBadRequest
		response = "source and destination are the same account"
	case errors.Is(err, domain.ErrInvalidAmount):
		status = http.StatusBadRequest
		response = "amount must be positive"
	default:
		var hibernating *domain.AccountHibernatingError
		if errors.As(err, &hibernating) {
			status = http.StatusConflict
			response = "account hibernating"
		}
	}

	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, message, "account-or-transfer-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, message, "account-or-transfer-id", id, "error", err)
	}
	writeError(w, status, response)
}
