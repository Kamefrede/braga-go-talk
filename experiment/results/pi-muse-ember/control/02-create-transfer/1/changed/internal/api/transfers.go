package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"grumblewick/internal/domain"
)

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

// newTransferID returns a random RFC 4122 version 4 UUID.
func newTransferID() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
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
		s.log.WarnContext(ctx, "create transfer requested with unknown currency",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "create transfer requested with invalid amount",
			"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", currency)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "create transfer requested between same account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	lookup := func(id string) (domain.Account, bool) {
		acct, err := s.store.Account(id)
		if err == nil {
			return acct, true
		}
		var hib *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer account not found", "account-id", id, "error", err)
			writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "transfer account closed", "account-id", id, "error", err)
			writeError(w, http.StatusConflict, domain.ErrAccountClosed.Error())
		case errors.As(err, &hib):
			s.log.WarnContext(ctx, "transfer account hibernating", "account-id", id, "error", err)
			writeError(w, http.StatusConflict, hib.Error())
		default:
			s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return domain.Account{}, false
	}

	from, ok := lookup(req.FromAccount)
	if !ok {
		return
	}
	to, ok := lookup(req.ToAccount)
	if !ok {
		return
	}

	id, err := newTransferID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	createdAt := time.Now().UTC()
	amount := domain.Money{Amount: req.Amount, Currency: currency}
	transfer := domain.Transfer{
		ID: id, FromAccount: req.FromAccount, ToAccount: req.ToAccount,
		Amount: amount, Memo: req.Memo, CreatedAt: createdAt,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(amount)
		transfer.Fee = &fee
		settlesOn := domain.NextBusinessDay(createdAt)
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		var hib *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "applying transfer failed: account not found", "transfer-id", id, "error", err)
			writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "applying transfer failed: account closed", "transfer-id", id, "error", err)
			writeError(w, http.StatusConflict, domain.ErrAccountClosed.Error())
		case errors.As(err, &hib):
			s.log.WarnContext(ctx, "applying transfer failed: account hibernating", "transfer-id", id, "error", err)
			writeError(w, http.StatusConflict, hib.Error())
		case errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "applying transfer failed: insufficient funds", "transfer-id", id, "from-account", req.FromAccount, "amount", req.Amount, "currency", currency, "error", err)
			writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrCurrencyMismatch):
			s.log.WarnContext(ctx, "applying transfer failed: invalid transfer", "transfer-id", id, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "applying transfer failed", "transfer-id", id, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID, "from-account", transfer.FromAccount, "to-account", transfer.ToAccount, "amount", req.Amount, "currency", currency)
	writeJSON(w, http.StatusCreated, transfer)
}
