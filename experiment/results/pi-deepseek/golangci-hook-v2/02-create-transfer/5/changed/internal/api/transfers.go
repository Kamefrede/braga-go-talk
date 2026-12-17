package api

import (
	"encoding/json"
	"errors"
	"fmt"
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request is not valid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req.ToAccount, err)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(transfer.CreatedAt))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, "", err)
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

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer rejected: account not found", "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer rejected: account closed", "account-id", accountID, "error", err)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer rejected: account hibernating",
			"account-id", hibernating.AccountID,
			"hibernating-since", hibernating.Since,
			"wake-up-fee", hibernating.WakeUpFee,
		)
		writeError(w, http.StatusConflict, fmt.Sprintf("%s; wake-up fee is %s", hibernating.Error(), hibernating.WakeUpFee))
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer rejected: same account", "account-id", accountID, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer rejected: invalid amount", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected: currency mismatch", "error", err)
		writeError(w, http.StatusBadRequest, "account currency does not match transfer currency")
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected: insufficient funds", "error", err)
		writeError(w, http.StatusUnprocessableEntity, "insufficient funds")
	default:
		s.log.ErrorContext(ctx, "creating transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
