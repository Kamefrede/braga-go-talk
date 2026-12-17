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
		s.log.WarnContext(ctx, "creating transfer: invalid request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "creating transfer: missing account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "creating transfer: unknown currency",
			"currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Both accounts are fetched up front: besides validating that they
	// exist and are usable, their owners decide whether the transfer is
	// free and immediate (same customer) or fee-bearing and settling on
	// the next business day (different customers).
	fetchAccount := func(id string) (domain.Account, bool) {
		account, err := s.store.Account(id)
		if err == nil {
			return account, true
		}
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "creating transfer: account not found",
				"account-id", id, "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrAccountClosed) || hibernating:
			s.log.WarnContext(ctx, "creating transfer: account not usable",
				"account-id", id, "error", err)
			writeError(w, http.StatusConflict, err.Error())
		default:
			s.log.ErrorContext(ctx, "creating transfer: looking up account failed",
				"account-id", id, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return domain.Account{}, false
	}

	from, ok := fetchAccount(req.FromAccount)
	if !ok {
		return
	}
	to, ok := fetchAccount(req.ToAccount)
	if !ok {
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}
	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      amount,
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		_, hibernating := errors.AsType[*domain.AccountHibernatingError](err)
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "creating transfer: account not found",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrAccountClosed) || hibernating:
			s.log.WarnContext(ctx, "creating transfer: account not usable",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrSameAccount),
			errors.Is(err, domain.ErrInvalidAmount),
			errors.Is(err, domain.ErrCurrencyMismatch),
			errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "creating transfer: rejected",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount,
				"amount", req.Amount, "currency", string(currency), "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.log.ErrorContext(ctx, "creating transfer: applying transfer failed",
				"transfer-id", transfer.ID,
				"from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", req.FromAccount, "to-account", req.ToAccount,
		"from-customer", from.CustomerID, "to-customer", to.CustomerID,
		"amount", req.Amount, "currency", string(currency))
	writeJSON(w, http.StatusCreated, transfer)
}
