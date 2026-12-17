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
		writeError(w, http.StatusBadRequest, "invalid JSON request")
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
		status, message := transferStoreError(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "looking up transfer source failed", "account-id", req.FromAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer source is unavailable", "account-id", req.FromAccount, "error", err)
		}
		writeError(w, status, message)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		status, message := transferStoreError(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "looking up transfer destination failed", "account-id", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer destination is unavailable", "account-id", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
		return
	}

	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferStoreError(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed", "transfer-id", transfer.ID, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "transfer-id", transfer.ID, "from-account", transfer.FromAccount, "to-account", transfer.ToAccount, "error", err)
		}
		writeError(w, status, message)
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

func transferStoreError(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	}
	if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
