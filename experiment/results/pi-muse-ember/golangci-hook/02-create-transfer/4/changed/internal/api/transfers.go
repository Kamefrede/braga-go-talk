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

// transferError maps a store (or currency-parsing) error to an HTTP status
// code and a client-facing message.
func transferError(err error) (int, string) {
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound), errors.Is(err, domain.ErrCustomerNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.As(err, &hibernating):
		return http.StatusConflict, "account hibernating"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}

// handleCreateTransfer moves money between two accounts and responds with
// the recorded domain.Transfer.
func (s *Server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "create transfer with invalid JSON", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// fail reports err at the level matching its mapped status.
	fail := func(err error) {
		status, message := transferError(err)
		if status >= http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "create transfer failed",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "create transfer rejected",
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		fail(err)
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		fail(err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		fail(err)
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
		fail(err)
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
