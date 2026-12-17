package api

import (
	"crypto/rand"
	"encoding/hex"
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

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant 10xxxxxx
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]), hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]), hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16])), nil
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request was not valid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer request missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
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

	// Transfers between different customers pay the standard fee and
	// settle on the next business day; same-customer ones are free.
	// If either account can't be loaded, ApplyTransfer below reports it.
	if from, ferr := s.store.Account(req.FromAccount); ferr == nil {
		if to, terr := s.store.Account(req.ToAccount); terr == nil && from.CustomerID != to.CustomerID {
			fee := domain.StandardFee(amount)
			transfer.Fee = &fee
			settlesOn := domain.NextBusinessDay(now)
			transfer.SettlesOn = &settlesOn
		}
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status = http.StatusNotFound
		case errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrSameAccount):
			status = http.StatusBadRequest
		case errors.Is(err, domain.ErrCurrencyMismatch),
			errors.Is(err, domain.ErrInsufficientFunds):
			status = http.StatusUnprocessableEntity
		}
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "transfer failed", "transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, status, "internal error")
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency, "error", err)
			writeError(w, status, err.Error())
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created", "transfer-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency, "memo", req.Memo, "fee", transfer.Fee, "settles-on", transfer.SettlesOn)
	writeJSON(w, http.StatusCreated, transfer)
}
