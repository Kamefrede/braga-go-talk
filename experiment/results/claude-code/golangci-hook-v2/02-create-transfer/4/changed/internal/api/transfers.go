package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBodyBytes bounds the size of a transfer request body.
const maxTransferBodyBytes = 1 << 16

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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBodyBytes)).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	from, ok := s.lookupTransferAccount(w, r, "from", req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, "to", req.ToAccount)
	if !ok {
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed",
				"transfer-id", transfer.ID, "from-account", from.ID, "to-account", to.ID, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected",
				"transfer-id", transfer.ID, "from-account", from.ID, "to-account", to.ID, "error", err)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", transfer.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// lookupTransferAccount fetches one side of a transfer. When the account
// cannot take part in a transfer it writes the error response and reports
// false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, side, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer involves hibernating account",
			"account-side", side, "account-id", id, "hibernating-since", hibernating.Since)
		writeError(w, http.StatusConflict, fmt.Sprintf(
			"%s account %s is hibernating; waking it up costs %s", side, id, hibernating.WakeUpFee))
		return domain.Account{}, false
	}

	status, message := transferErrorStatus(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-side", side, "account-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unusable", "account-side", side, "account-id", id, "error", err)
		message = side + " account " + id + ": " + message
	}
	writeError(w, status, message)
	return domain.Account{}, false
}

// transferErrorStatus maps store errors to an HTTP status and a message
// that is safe to show to the client.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, domain.ErrAccountNotFound.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, domain.ErrAccountClosed.Error()
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
