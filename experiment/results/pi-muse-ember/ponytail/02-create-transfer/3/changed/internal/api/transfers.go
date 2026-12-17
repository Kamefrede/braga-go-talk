package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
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

// newUUID returns a random (version 4) UUID. Stdlib only: no dependency
// needed for 16 random bytes and formatting.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant 10xxxxxx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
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
		s.log.WarnContext(ctx, "transfer requested in unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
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

	// Look up both accounts: we need their owners to decide fee/settlement,
	// and this surfaces closed/hibernating accounts distinctly.
	lookup := func(id string) (domain.Account, bool) {
		acct, err := s.store.Account(id)
		if err == nil {
			return acct, true
		}
		var hib *domain.AccountHibernatingError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "transfer references unknown account", "account-id", id)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "transfer references closed account", "account-id", id)
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.As(err, &hib):
			s.log.WarnContext(ctx, "transfer references hibernating account", "account-id", id, "hibernating-since", hib.Since)
			writeError(w, http.StatusConflict, err.Error())
		default:
			s.log.ErrorContext(ctx, "account lookup failed", "account-id", id, "error", err)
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

	id, err := newUUID()
	if err != nil {
		s.log.ErrorContext(ctx, "generating transfer id failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          id,
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		transfer.Fee = &fee
		settles := domain.NextBusinessDay(now)
		transfer.SettlesOn = &settles
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status = http.StatusNotFound
		case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrAccountClosed):
			status = http.StatusUnprocessableEntity
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch):
			status = http.StatusBadRequest
		default:
			var hib *domain.AccountHibernatingError
			if errors.As(err, &hib) {
				status = http.StatusConflict
			}
		}
		if status >= 500 {
			s.log.ErrorContext(ctx, "transfer failed", "transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, status, "internal error")
		} else {
			s.log.WarnContext(ctx, "transfer rejected", "transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, status, err.Error())
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created", "transfer-id", transfer.ID,
		"from-account", req.FromAccount, "to-account", req.ToAccount,
		"from-customer", from.CustomerID, "to-customer", to.CustomerID,
		"amount", req.Amount, "currency", currency)
	writeJSON(w, http.StatusCreated, transfer)
}
