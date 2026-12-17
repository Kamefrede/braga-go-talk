package api

import (
	"context"
	"encoding/json/v2"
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

	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.log.WarnContext(ctx, "reading transfer request failed", "error", err)
		writeError(w, http.StatusBadRequest, "could not read request body")
		return
	}

	var req transferRequest
	if err := json.Unmarshal(body, &req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "invalid transfer amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.log.WarnContext(ctx, "source account unavailable", "account-id", req.FromAccount, "error", err)
		s.writeTransferError(ctx, w, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.log.WarnContext(ctx, "destination account unavailable", "account-id", req.ToAccount, "error", err)
		s.writeTransferError(ctx, w, err)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	now := time.Now().UTC()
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
		s.log.WarnContext(ctx, "applying transfer failed",
			"transfer-id", transfer.ID,
			"from-account", transfer.FromAccount,
			"to-account", transfer.ToAccount,
			"error", err,
		)
		s.writeTransferError(ctx, w, err)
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

func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		writeError(w, http.StatusConflict, "account hibernating")
		return
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrCustomerNotFound):
		writeError(w, http.StatusNotFound, "customer not found")
	case errors.Is(err, domain.ErrAccountClosed):
		writeError(w, http.StatusConflict, "account closed")
	case errors.Is(err, domain.ErrInsufficientFunds):
		writeError(w, http.StatusConflict, "insufficient funds")
	case errors.Is(err, domain.ErrSameAccount):
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		writeError(w, http.StatusBadRequest, domain.ErrCurrencyMismatch.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "unhandled transfer error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
