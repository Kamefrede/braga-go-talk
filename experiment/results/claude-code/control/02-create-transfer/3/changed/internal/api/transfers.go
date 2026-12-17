package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"grumblewick/internal/domain"
)

// maxTransferBody bounds the request body; a transfer request is tiny.
const maxTransferBody = 16 << 10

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
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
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

	// Look both accounts up first: this reports closed and hibernating
	// accounts precisely and tells us whether the customers differ.
	from, ok := s.lookupTransferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	to, ok := s.lookupTransferAccount(w, r, req.ToAccount)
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
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	logAttrs := []any{
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		status, message := transferErrorStatus(err)
		if status >= http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "recording transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded", append(logAttrs, "cross-customer", transfer.Fee != nil)...)
	writeJSON(w, http.StatusCreated, transfer)
}

// lookupTransferAccount fetches an account taking part in a transfer. If the
// account cannot be used it writes the error response and returns false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer involves hibernating account", "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf(
			"account %s is hibernating; waking it up costs %s", id, hibernating.WakeUpFee))
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer involves closed account", "account-id", id)
		writeError(w, http.StatusConflict, fmt.Sprintf("account %s is closed", id))
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer involves unknown account", "account-id", id)
		writeError(w, http.StatusNotFound, fmt.Sprintf("account %s not found", id))
	default:
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
	return domain.Account{}, false
}

// transferErrorStatus maps an ApplyTransfer error to a status and a message
// that is safe to show the client.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		// An account was closed or put to sleep after we looked it up.
		return http.StatusConflict, "account is no longer available"
	default:
		return http.StatusInternalServerError, "internal error"
	}
}

// newUUID returns a random (version 4) UUID in its canonical form.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 9562 variant

	var buf [36]byte
	hex.Encode(buf[0:8], b[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], b[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], b[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], b[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], b[10:16])
	return string(buf[:]), nil
}
