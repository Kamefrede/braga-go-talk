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

// maxTransferRequestBytes bounds the size of a transfer request body.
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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTransferRequestBytes)).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request body", "error", err)
		writeError(w, http.StatusBadRequest, "request body must be a JSON transfer request")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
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
	if req.FromAccount == req.ToAccount {
		writeError(w, http.StatusUnprocessableEntity, domain.ErrSameAccount.Error())
		return
	}

	// The store does not know about customers when applying a transfer, so
	// look both accounts up first to decide whether a fee applies. This also
	// lets closed and hibernating accounts be reported precisely.
	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: from.ID,
		ToAccount:   to.ID,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	crossCustomer := from.CustomerID != to.CustomerID
	if crossCustomer {
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(transfer.CreatedAt)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
		"cross-customer", crossCustomer,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// writeTransferError maps a store error for a transfer request to a response.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	ctx := r.Context()
	attrs := []any{
		"from-account", req.FromAccount,
		"to-account", req.ToAccount,
		"amount", req.Amount,
		"currency", req.Currency,
		"error", err,
	}

	var hibernating *domain.AccountHibernatingError
	var status int
	var message string
	switch {
	case errors.As(err, &hibernating):
		status = http.StatusConflict
		message = fmt.Sprintf("%s; waking it up costs %s", hibernating.Error(), hibernating.WakeUpFee)
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, "insufficient funds"
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, "currency does not match both accounts"
	case errors.Is(err, domain.ErrSameAccount):
		status, message = http.StatusUnprocessableEntity, domain.ErrSameAccount.Error()
	case errors.Is(err, domain.ErrInvalidAmount):
		status, message = http.StatusBadRequest, domain.ErrInvalidAmount.Error()
	default:
		s.log.ErrorContext(ctx, "transfer failed", attrs...)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.log.WarnContext(ctx, "transfer rejected", append(attrs, "status", status)...)
	writeError(w, status, message)
}
