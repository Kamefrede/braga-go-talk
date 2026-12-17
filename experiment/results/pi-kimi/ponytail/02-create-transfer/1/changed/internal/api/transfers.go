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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.log.WarnContext(ctx, "transfer source account unavailable", "account-id", req.FromAccount, "error", err)
		writeError(w, http.StatusNotFound, "source account not found")
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.log.WarnContext(ctx, "transfer destination account unavailable", "account-id", req.ToAccount, "error", err)
		writeError(w, http.StatusNotFound, "destination account not found")
		return
	}

	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		s.log.ErrorContext(ctx, "generating transfer ID failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: domain.Currency(req.Currency)},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := http.StatusInternalServerError, "internal error"
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status, message = http.StatusNotFound, "account not found"
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, err.Error()
		}
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed", "transfer-id", transfer.ID, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "transfer-id", transfer.ID, "error", err)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded", "transfer-id", transfer.ID, "from-account", transfer.FromAccount, "to-account", transfer.ToAccount, "amount", transfer.Amount.String())
	writeJSON(w, http.StatusCreated, transfer)
}
