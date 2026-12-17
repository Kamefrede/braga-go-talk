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
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		s.log.WarnContext(ctx, "invalid transfer amount", "amount", req.Amount)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferAccountError(w, r, "from", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferAccountError(w, r, "to", req.ToAccount, err)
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
		fee := domain.StandardFee(transfer.Amount)
		settlesOn := domain.NextBusinessDay(now)
		transfer.Fee = &fee
		transfer.SettlesOn = &settlesOn
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeApplyTransferError(w, r, transfer, err)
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

func (s *Server) writeTransferAccountError(w http.ResponseWriter, r *http.Request, side, accountID string, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "side", side, "account-id", accountID)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account closed", "side", side, "account-id", accountID)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer account hibernating",
			"side", side,
			"account-id", accountID,
			"since", hibernating.Since,
			"wake-up-fee", hibernating.WakeUpFee,
		)
		writeError(w, http.StatusLocked, hibernating.Error())
	default:
		s.log.ErrorContext(ctx, "transfer account lookup failed", "side", side, "account-id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func (s *Server) writeApplyTransferError(w http.ResponseWriter, r *http.Request, transfer domain.Transfer, err error) {
	ctx := r.Context()
	var hibernating *domain.AccountHibernatingError
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		s.log.WarnContext(ctx, "transfer account not found", "transfer-id", transfer.ID)
		writeError(w, http.StatusNotFound, "account not found")
	case errors.Is(err, domain.ErrAccountClosed):
		s.log.WarnContext(ctx, "transfer account closed", "transfer-id", transfer.ID)
		writeError(w, http.StatusConflict, "account closed")
	case errors.As(err, &hibernating):
		s.log.WarnContext(ctx, "transfer account hibernating", "transfer-id", transfer.ID, "account-id", hibernating.AccountID)
		writeError(w, http.StatusLocked, hibernating.Error())
	case errors.Is(err, domain.ErrSameAccount):
		s.log.WarnContext(ctx, "transfer to same account", "transfer-id", transfer.ID, "account-id", transfer.FromAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
	case errors.Is(err, domain.ErrInvalidAmount):
		s.log.WarnContext(ctx, "invalid transfer amount", "transfer-id", transfer.ID)
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
	case errors.Is(err, domain.ErrCurrencyMismatch):
		s.log.WarnContext(ctx, "transfer currency mismatch",
			"transfer-id", transfer.ID,
			"currency", transfer.Amount.Currency,
			"from-account", transfer.FromAccount,
			"to-account", transfer.ToAccount,
		)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrCurrencyMismatch.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		s.log.WarnContext(ctx, "insufficient funds", "transfer-id", transfer.ID, "from-account", transfer.FromAccount)
		writeError(w, http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error())
	default:
		s.log.ErrorContext(ctx, "recording transfer failed", "transfer-id", transfer.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
