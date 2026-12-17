package api

import (
	"encoding/json"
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

	var req transferRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "transfer request could not be decoded", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	// Reject trailing data after the JSON body, e.g. a second value.
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		s.log.WarnContext(ctx, "transfer request has trailing data", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer request has same source and destination account", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer request has non-positive amount", "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	fail := func(err error) {
		status, message := transferErrorStatus(err)
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "transfer failed", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		}
		writeError(w, status, message)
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
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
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

// transferErrorStatus maps store and domain errors to HTTP status codes.
// Client-caused problems are 4xx: 404 for a missing account, 409 for a
// conflict with an account's current state, and 400 for anything else the
// request got wrong. Unexpected errors are 500s.
func transferErrorStatus(err error) (int, string) {
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		return http.StatusConflict, hibernating.Error()
	}
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, domain.ErrAccountNotFound.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, domain.ErrAccountClosed.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusConflict, domain.ErrInsufficientFunds.Error()
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrUnknownCurrency):
		return http.StatusBadRequest, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
