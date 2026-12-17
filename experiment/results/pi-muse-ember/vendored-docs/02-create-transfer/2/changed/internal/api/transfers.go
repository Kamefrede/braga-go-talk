package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer requested in unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}
	if amount.Amount == 0 {
		s.log.WarnContext(ctx, "transfer requested with zero amount",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount.Amount, "currency", currency)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	// Look up both accounts up front: we need their owning customers to
	// decide on the fee and settlement date, and Account reports closed
	// and hibernating accounts distinctly (unlike ApplyTransfer).
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeAccountError(ctx, w, req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeAccountError(ctx, w, req.ToAccount, err)
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(), // proper (v4) UUID from the stdlib uuid package (Go 1.27)
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Transfers between different customers carry the standard fee and
	// settle on the next business day; own-customer transfers are free
	// and settle immediately, so both fields stay nil for them.
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, transfer, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		slog.String("transfer-id", transfer.ID),
		slog.String("from-account", transfer.FromAccount),
		slog.String("to-account", transfer.ToAccount),
		slog.Int64("amount", transfer.Amount.Amount),
		slog.String("currency", string(transfer.Amount.Currency)),
		slog.String("memo", transfer.Memo),
		slog.Bool("fee-applies", transfer.Fee != nil),
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeAccountError maps an error from store.Account to a status code.
func (s *Server) writeAccountError(ctx context.Context, w http.ResponseWriter, accountID string, err error) {
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer references unknown account", "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer references closed account", "account-id", accountID, "error", err)
		writeError(w, http.StatusConflict, err.Error())
	default:
		// errors.AsType is the type-safe, generic form of errors.As (Go 1.26).
		if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.WarnContext(ctx, "transfer references hibernating account",
				"account-id", accountID,
				"hibernating-since", hibernating.Since.Format(time.DateOnly),
				"wake-up-fee", hibernating.WakeUpFee.String(),
				"error", err)
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.log.ErrorContext(ctx, "looking up account for transfer failed", "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// writeTransferError maps an error from store.ApplyTransfer to a status code.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, transfer domain.Transfer, err error) {
	attrs := []any{
		slog.String("transfer-id", transfer.ID),
		slog.String("from-account", transfer.FromAccount),
		slog.String("to-account", transfer.ToAccount),
		slog.Int64("amount", transfer.Amount.Amount),
		slog.String("currency", string(transfer.Amount.Currency)),
		"error", err,
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer references unknown or inactive account", attrs...)
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer rejected as invalid", attrs...)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer rejected for insufficient funds", attrs...)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.log.ErrorContext(ctx, "applying transfer failed", attrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
