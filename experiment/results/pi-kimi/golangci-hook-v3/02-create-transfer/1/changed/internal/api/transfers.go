package api

import (
	"encoding/json"
	"errors"
	"io"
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
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		s.log.WarnContext(ctx, "transfer request contains multiple JSON values")
		writeError(w, http.StatusBadRequest, "request must contain a single JSON object")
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
		s.writeTransferError(w, r, req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req.ToAccount, err)
		return
	}

	now := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req.FromAccount, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	ctx := r.Context()
	status := http.StatusInternalServerError
	message := "internal error"
	_, isHibernating := errors.AsType[*domain.AccountHibernatingError](err)

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status = http.StatusNotFound
		message = "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status = http.StatusConflict
		message = "account closed"
	case isHibernating:
		status = http.StatusConflict
		message = "account hibernating"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status = http.StatusConflict
		message = "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status = http.StatusBadRequest
		message = "currency mismatch"
	case errors.Is(err, domain.ErrSameAccount):
		status = http.StatusBadRequest
		message = domain.ErrSameAccount.Error()
	case errors.Is(err, domain.ErrInvalidAmount):
		status = http.StatusBadRequest
		message = domain.ErrInvalidAmount.Error()
	default:
		s.log.ErrorContext(ctx, "recording transfer failed", "account-id", accountID, "error", err)
		writeError(w, status, message)
		return
	}

	s.log.WarnContext(ctx, "transfer rejected", "account-id", accountID, "error", err, "status", status)
	writeError(w, status, message)
}
