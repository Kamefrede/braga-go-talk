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

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer with unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer to same account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer with invalid amount", "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeStoreError(w, r, "looking up source account failed", err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeStoreError(w, r, "looking up destination account failed", err)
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
		s.writeStoreError(w, r, "applying transfer failed", err)
		return
	}

	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID, "from-account", transfer.FromAccount, "to-account", transfer.ToAccount, "amount", transfer.Amount.Amount, "currency", transfer.Amount.Currency)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeStoreError maps domain/store errors to HTTP status codes.
func (s *Server) writeStoreError(w http.ResponseWriter, r *http.Request, message string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, message, "error", err, "account-id", hibernating.AccountID)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrAccountClosed), errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, message, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, message, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
