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

// maxTransferRequestBytes bounds the request body; a transfer request is tiny.
const maxTransferRequestBytes = 64 << 10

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
	r.Body = http.MaxBytesReader(w, r.Body, maxTransferRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "malformed transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer request")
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
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	// Look both accounts up to learn who owns them. Customer ownership never
	// changes, so it is safe to decide on the fee before ApplyTransfer
	// re-checks status, currency and funds under the store's lock.
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeAccountError(w, r, "source", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeAccountError(w, r, "destination", req.ToAccount, err)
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
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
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
		"cross-customer", crossCustomer,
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

	s.log.InfoContext(ctx, "transfer created", logAttrs...)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeAccountError reports why an account cannot take part in a transfer.
// Only the sender gets details about hibernation, since the destination may
// belong to someone else.
func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, role, accountID string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer references unknown account", "account-role", role, "account-id", accountID)
		writeError(w, http.StatusNotFound, role+" account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer references closed account", "account-role", role, "account-id", accountID)
		writeError(w, http.StatusConflict, role+" account is closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer references hibernating account", "account-role", role, "account-id", accountID)
		if role == "source" {
			writeError(w, http.StatusConflict, fmt.Sprintf(
				"source account is hibernating; waking it up costs %s", hibernating.WakeUpFee))
		} else {
			writeError(w, http.StatusConflict, "destination account cannot receive transfers")
		}
	default:
		s.log.ErrorContext(ctx, "looking up account failed", "account-role", role, "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// transferErrorStatus maps an ApplyTransfer error to a response.
func transferErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrAccountNotFound):
		// The account was closed or put to sleep since we looked it up.
		return http.StatusConflict, "account is no longer active"
	case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, err.Error()
	default:
		return http.StatusInternalServerError, "internal error"
	}
}
