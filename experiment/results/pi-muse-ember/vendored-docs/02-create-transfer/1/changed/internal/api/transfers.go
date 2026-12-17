package api

import (
	"context"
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
		s.log.WarnContext(ctx, "creating transfer: invalid request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "creating transfer: unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "creating transfer: missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "creating transfer: amount must be positive", "error", domain.ErrInvalidAmount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	// Look up both accounts to find out whether they belong to the same
	// customer. Same-customer transfers are free and settle immediately;
	// transfers to another customer carry the standard fee and settle on
	// the next business day.
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.log.WarnContext(ctx, "creating transfer: source account lookup failed", "from-account", req.FromAccount, "error", err)
		s.writeTransferError(ctx, w, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.log.WarnContext(ctx, "creating transfer: destination account lookup failed", "to-account", req.ToAccount, "error", err)
		s.writeTransferError(ctx, w, err)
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
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(ctx, w, err)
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

// writeTransferError maps a store/domain error to an HTTP status code.
func (s *Server) writeTransferError(ctx context.Context, w http.ResponseWriter, err error) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer failed: account not found", "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
	case errors.Is(err, domain.ErrAccountClosed), errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer failed: account unavailable", "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer failed: insufficient funds", "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer failed: invalid request", "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
