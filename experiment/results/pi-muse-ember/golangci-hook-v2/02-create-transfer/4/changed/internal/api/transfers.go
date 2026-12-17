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
		s.log.WarnContext(ctx, "create transfer requested with invalid body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "create transfer requested with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "create transfer requested without both accounts", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "create transfer requested with invalid amount", "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	// Look up both accounts to decide whether this is a transfer between
	// two accounts of the same customer (free, settles immediately) or
	// between different customers (standard fee, next business day).
	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferAccountError(w, r, req.FromAccount, err)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferAccountError(w, r, req.ToAccount, err)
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
	if fromAccount.CustomerID != toAccount.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferStoreError(w, r, transfer, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"same-customer", fromAccount.CustomerID == toAccount.CustomerID,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferAccountError maps an error from looking up one of the
// transfer's accounts to an HTTP response.
func (s *Server) writeTransferAccountError(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	ctx := r.Context()
	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer requested for unknown account", "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer requested for closed account", "account-id", accountID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrAccountClosed.Error())
	case errors.As(err, &hibernatingErr):
		s.log.WarnContext(ctx, "transfer requested for hibernating account", "account-id", accountID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.log.ErrorContext(ctx, "looking up account for transfer failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// writeTransferStoreError maps an error from recording the transfer to an
// HTTP response.
func (s *Server) writeTransferStoreError(w http.ResponseWriter, r *http.Request, transfer domain.Transfer, err error) {
	ctx := r.Context()
	logAttrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"error", err,
	}
	var hibernatingErr *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer requested for unknown account", logAttrs...)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer requested for closed account", logAttrs...)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrAccountClosed.Error())
	case errors.As(err, &hibernatingErr):
		s.log.WarnContext(ctx, "transfer requested for hibernating account", logAttrs...)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer failed due to insufficient funds", logAttrs...)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer failed due to currency mismatch", logAttrs...)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrCurrencyMismatch.Error())
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer requested to same account", logAttrs...)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer requested with invalid amount", logAttrs...)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer requested with unknown currency", logAttrs...)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "creating transfer failed", logAttrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
