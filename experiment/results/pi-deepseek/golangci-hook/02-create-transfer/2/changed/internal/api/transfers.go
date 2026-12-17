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
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer missing account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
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
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}

	writeStoreError := func(err error) {
		if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
			s.log.WarnContext(ctx, "transfer involves hibernating account",
				"account-id", hib.AccountID, "error", err)
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		switch {
		case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
			s.log.WarnContext(ctx, "transfer account not found", "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "transfer rejected", "error", err)
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch),
			errors.Is(err, domain.ErrUnknownCurrency):
			s.log.WarnContext(ctx, "invalid transfer", "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "transfer failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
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
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		writeStoreError(err)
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
