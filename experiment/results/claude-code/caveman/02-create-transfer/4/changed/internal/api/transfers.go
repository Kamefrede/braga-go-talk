package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

// maxTransferBody caps the size of a transfer request body.
const maxTransferBody = 1 << 16

type transferRequest struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
}

// hibernatingResponse tells the client how to wake a hibernating account.
type hibernatingResponse struct {
	Error            string       `json:"error"`
	AccountID        string       `json:"account_id"`
	HibernatingSince time.Time    `json:"hibernating_since"`
	WakeUpFee        domain.Money `json:"wake_up_fee"`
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
		writeError(w, http.StatusBadRequest, "request body must be a valid transfer JSON object")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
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
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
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
		if status == http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "applying transfer failed", append(logAttrs, "error", err)...)
		} else {
			s.log.WarnContext(ctx, "transfer rejected", append(logAttrs, "error", err)...)
		}
		writeError(w, status, message)
		return
	}

	s.log.InfoContext(ctx, "transfer created", append(logAttrs, "cross-customer", transfer.Fee != nil)...)
	writeJSON(w, http.StatusCreated, transfer)
}

// lookupTransferAccount loads an account taking part in a transfer. If the
// account cannot be used it writes the error response and returns false.
func (s *Server) lookupTransferAccount(w http.ResponseWriter, r *http.Request, id string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(id)
	if err == nil {
		return account, true
	}

	var hibernating *domain.AccountHibernatingError
	if errors.As(err, &hibernating) {
		s.log.WarnContext(ctx, "transfer touches hibernating account",
			"account-id", id, "hibernating-since", hibernating.Since)
		writeJSON(w, http.StatusConflict, hibernatingResponse{
			Error:            "account is hibernating",
			AccountID:        hibernating.AccountID,
			HibernatingSince: hibernating.Since,
			WakeUpFee:        hibernating.WakeUpFee,
		})
		return domain.Account{}, false
	}

	status, message := transferErrorStatus(err)
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(ctx, "looking up transfer account failed", "account-id", id, "error", err)
	} else {
		s.log.WarnContext(ctx, "transfer account unusable", "account-id", id, "error", err)
	}
	writeError(w, status, message)
	return domain.Account{}, false
}

// transferErrorStatus maps store errors to an HTTP status and a message that
// is safe to show to clients.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		return http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		return http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount),
		errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrCurrencyMismatch):
		return http.StatusUnprocessableEntity, err.Error()
	}
	var hibernating *domain.AccountHibernatingError
	if errors.As(err, &hibernating) {
		return http.StatusConflict, "account is hibernating"
	}
	return http.StatusInternalServerError, "internal error"
}
