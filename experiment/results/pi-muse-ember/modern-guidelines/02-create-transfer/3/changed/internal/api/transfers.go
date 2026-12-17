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
		s.log.WarnContext(ctx, "create transfer: invalid request body", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "create transfer: missing account",
			"from-account", req.FromAccount, "to-account", req.ToAccount)
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "create transfer: unknown currency",
			"currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	amount := domain.Money{Amount: req.Amount, Currency: currency}

	// Look up both accounts up front: we need their owners to decide
	// whether a fee applies, and Account reports closed/hibernating
	// accounts distinctly.
	lookup := func(id string) (domain.Account, bool) {
		account, err := s.store.Account(id)
		if err == nil {
			return account, true
		}
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "create transfer: account not found",
				"account-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "create transfer: account closed",
				"account-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusConflict, "account closed")
		default:
			if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
				s.log.WarnContext(ctx, "create transfer: account hibernating",
					"account-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
				writeError(w, http.StatusConflict, err.Error())
			} else {
				s.log.ErrorContext(ctx, "create transfer: looking up account failed",
					"account-id", id, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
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
	// immediately; transfers to another customer carry the standard fee
	// and settle on the next business day.
	if from.CustomerID != to.CustomerID {
		transfer.Fee = new(domain.StandardFee(amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		switch {
		case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
			s.log.WarnContext(ctx, "create transfer: invalid transfer",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrAccountNotFound):
			s.log.WarnContext(ctx, "create transfer: account not found",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, domain.ErrAccountClosed):
			s.log.WarnContext(ctx, "create transfer: account closed",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
			writeError(w, http.StatusConflict, "account closed")
		case errors.Is(err, domain.ErrCurrencyMismatch), errors.Is(err, domain.ErrInsufficientFunds):
			s.log.WarnContext(ctx, "create transfer: transfer rejected",
				"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount, "error", err)
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			if _, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
				s.log.WarnContext(ctx, "create transfer: account hibernating",
					"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "error", err)
				writeError(w, http.StatusConflict, err.Error())
			} else {
				s.log.ErrorContext(ctx, "create transfer: applying transfer failed",
					"transfer-id", transfer.ID, "from-account", req.FromAccount, "to-account", req.ToAccount, "amount", amount, "error", err)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", transfer.ID,
		"from-account", req.FromAccount, "to-account", req.ToAccount,
		"amount", amount, "currency", currency, "memo", req.Memo)
	if transfer.Fee != nil {
		s.log.InfoContext(ctx, "transfer fee applied",
			"transfer-id", transfer.ID, "fee", *transfer.Fee, "settles-on", transfer.SettlesOn.Format(time.DateOnly))
	}
	writeJSON(w, http.StatusCreated, transfer)
}
