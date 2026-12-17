package api

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBody caps the size of a transfer request body.
const maxTransferBody = 1 << 20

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
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxTransferBody), &req); err != nil {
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

	from, ok := s.lookupTransferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, req.ToAccount)
	if !ok {
		return
	}

	now := time.Now().UTC()
	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
		t.Fee = new(domain.StandardFee(t.Amount))
		t.SettlesOn = new(domain.NextBusinessDay(now))
	}

	logAttrs := []any{
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
	}

	if err := s.store.ApplyTransfer(t); err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created", append(logAttrs, "cross-customer", crossCustomer)...)
	writeJSON(w, http.StatusCreated, t)
}

// lookupTransferAccount fetches an account taking part in a transfer. On
// failure it writes the error response and returns false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	a, err := s.store.Account(id)
	if err != nil {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer account unavailable", "account-id", id, "error", err)
		}
		writeError(w, status, message)
		return domain.Account{}, false
	}
	return a, true
}

// transferErrorStatus maps store errors to an HTTP status and a message
// that is safe to show to clients.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	}
	if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, err.Error()
	}
	return http.StatusInternalServerError, "internal error"
}
