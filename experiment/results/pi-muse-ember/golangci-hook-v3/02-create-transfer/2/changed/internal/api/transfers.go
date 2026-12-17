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
		s.log.WarnContext(ctx, "transfer request has unknown currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount := domain.Money{Amount: req.Amount, Currency: currency}

	if amount.Amount <= 0 {
		s.log.WarnContext(ctx, "transfer request has invalid amount", "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer request uses the same account for source and destination", "from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
		return
	}

	fromAccount, ok := s.transferAccount(w, r, req.FromAccount)
	if !ok {
		return
	}
	toAccount, ok := s.transferAccount(w, r, req.ToAccount)
	if !ok {
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	// Transfers between a customer's own accounts are free and settle
	// immediately; transfers to another customer attract the standard
	// fee and settle on the next business day.
	if fromAccount.CustomerID != toAccount.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, err, req)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

// transferAccount looks up an account for a transfer, writing the
// appropriate error response and reporting false if the lookup fails.
func (s *Server) transferAccount(w http.ResponseWriter, r *http.Request, accountID string) (domain.Account, bool) {
	ctx := r.Context()
	account, err := s.store.Account(accountID)
	if err == nil {
		return account, true
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "transfer references unknown account", "account-id", accountID, "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		return domain.Account{}, false
	}
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "transfer references hibernating account", "account-id", accountID, "error", err)
		writeError(w, http.StatusBadRequest, hibernating.Error())
		return domain.Account{}, false
	}
	if errors.Is(err, domain.ErrAccountClosed) {
		s.log.WarnContext(ctx, "transfer references closed account", "account-id", accountID, "error", err)
		writeError(w, http.StatusBadRequest, domain.ErrAccountClosed.Error())
		return domain.Account{}, false
	}
	s.log.ErrorContext(ctx, "looking up account for transfer failed", "account-id", accountID, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
	return domain.Account{}, false
}

// writeTransferError maps errors from the store to HTTP status codes.
func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, err error, req transferRequest) {
	ctx := r.Context()

	if errors.Is(err, domain.ErrAccountNotFound) {
		s.log.WarnContext(ctx, "account not found for transfer", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		writeError(w, http.StatusNotFound, domain.ErrAccountNotFound.Error())
		return
	}
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, "account hibernating for transfer", "from-account", req.FromAccount, "to-account", req.ToAccount, "account-id", hibernating.AccountID, "error", err)
		writeError(w, http.StatusBadRequest, hibernating.Error())
		return
	}
	if errors.Is(err, domain.ErrAccountClosed) ||
		errors.Is(err, domain.ErrInsufficientFunds) ||
		errors.Is(err, domain.ErrCurrencyMismatch) ||
		errors.Is(err, domain.ErrSameAccount) ||
		errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrUnknownCurrency) {
		s.log.WarnContext(ctx, "transfer rejected", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.log.ErrorContext(ctx, "creating transfer failed", "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
