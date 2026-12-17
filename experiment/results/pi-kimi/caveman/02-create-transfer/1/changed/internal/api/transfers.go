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
	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "decoding transfer request failed", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer requested with invalid currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, "loading source account failed", err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, "loading destination account failed", err)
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
		s.writeTransferError(w, r, "recording transfer failed", err)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, action string, err error) {
	status := http.StatusInternalServerError
	message := "internal error"

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed), errors.As(err, &hibernating):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, err.Error()
	}

	if status == http.StatusInternalServerError {
		s.log.ErrorContext(r.Context(), action, "error", err)
	} else {
		s.log.WarnContext(r.Context(), action, "error", err)
	}
	writeError(w, status, message)
}

// newTransferID returns a random, RFC 4122 version 4 UUID.
func newTransferID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}
