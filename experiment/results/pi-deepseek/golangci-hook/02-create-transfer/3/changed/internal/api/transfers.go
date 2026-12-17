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
		s.log.WarnContext(ctx, "transfer missing account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer amount not positive", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer currency invalid", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.handleTransferError(w, r, "source", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.handleTransferError(w, r, "destination", req.ToAccount, err)
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	createdAt := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   createdAt,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		settlesOn := domain.NextBusinessDay(createdAt)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.handleTransferError(w, r, "apply", req.FromAccount, err)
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

func (s *Server) handleTransferError(w http.ResponseWriter, r *http.Request, stage, accountID string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError

	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "stage", stage, "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account closed", "stage", stage, "account-id", accountID, "error", err)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer account hibernating",
			"stage", stage,
			"account-id", accountID,
			"hibernating-since", hibernating.Since,
			"error", err,
		)
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer to same account", "stage", stage, "account-id", accountID, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "transfer with invalid amount", "stage", stage, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer currency mismatch", "stage", stage, "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "transfer with insufficient funds", "stage", stage, "account-id", accountID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, domain.ErrUnknownCurrency):
		s.log.WarnContext(ctx, "transfer with unknown currency", "stage", stage, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.log.ErrorContext(ctx, "transfer failed", "stage", stage, "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
