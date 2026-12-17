package api

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"
	"uuid"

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
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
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

	writeStoreError := func(err error) {
		status := http.StatusInternalServerError
		message := "internal error"
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)

		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status, message = http.StatusNotFound, "account not found"
		case errors.Is(err, domain.ErrSameAccount):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrInvalidAmount):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrCurrencyMismatch):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, err.Error()
		case errors.Is(err, domain.ErrAccountClosed), hibernating:
			status, message = http.StatusConflict, err.Error()
		}

		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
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

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		writeStoreError(err)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount,
	)
	writeJSON(w, http.StatusCreated, transfer)
}
