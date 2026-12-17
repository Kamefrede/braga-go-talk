package api

import (
	"encoding/json"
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency", "from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, err, req.FromAccount, req.ToAccount)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, err, req.FromAccount, req.ToAccount)
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Transfers between a customer's own accounts are free and settle
	// immediately; transfers to another customer attract the standard
	// fee and settle on the next business day.
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, err, req.FromAccount, req.ToAccount)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"same-customer", from.CustomerID == to.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError logs err at the level matching its status and writes
// the corresponding HTTP error response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error, fromAccount, toAccount string) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	status := http.StatusInternalServerError
	message := "internal error"

	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.As(err, &hibernating):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, err.Error()
	}

	attrs := []any{
		"from-account", fromAccount,
		"to-account", toAccount,
		"error", err,
		"status", status,
	}
	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
	} else {
		s.log.WarnContext(ctx, "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
