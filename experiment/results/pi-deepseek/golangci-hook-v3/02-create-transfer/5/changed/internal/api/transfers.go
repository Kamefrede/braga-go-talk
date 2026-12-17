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
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer rejected", "reason", "missing account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"reason", "same account",
		)
		writeError(w, http.StatusBadRequest, "source and destination are the same account")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"reason", "invalid amount",
		)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer rejected",
			"from-account", req.FromAccount,
			"to-account", req.ToAccount,
			"reason", "invalid currency",
			"currency", req.Currency,
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.respondTransferError(w, r, err, req.FromAccount, req.ToAccount)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.respondTransferError(w, r, err, req.FromAccount, req.ToAccount)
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
	if fromAccount.CustomerID != toAccount.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.respondTransferError(w, r, err, req.FromAccount, req.ToAccount)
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

func (s *Server) respondTransferError(w http.ResponseWriter, r *http.Request, err error, fromAccount, toAccount string) {
	status, message := transferErrorStatus(err)
	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(r.Context(), "transfer failed",
			"from-account", fromAccount,
			"to-account", toAccount,
			"error", err,
		)
	} else {
		s.log.WarnContext(r.Context(), "transfer rejected",
			"from-account", fromAccount,
			"to-account", toAccount,
			"status", status,
			"error", err,
		)
	}
	writeError(w, status, message)
}

func transferErrorStatus(err error) (int, string) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, hibernating.Error()
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount):
		return http.StatusBadRequest, "source and destination are the same account"
	case errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, "amount must be positive"
	case errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, "unknown currency"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusUnprocessableEntity, "currency mismatch"
	case errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, "insufficient funds"
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
