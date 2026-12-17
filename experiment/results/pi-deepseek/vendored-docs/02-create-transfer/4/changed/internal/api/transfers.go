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
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.FromAccount == "" || req.ToAccount == "" {
		s.log.WarnContext(ctx, "transfer missing account")
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}
	if req.FromAccount == req.ToAccount {
		s.log.WarnContext(ctx, "transfer to same account", "account-id", req.FromAccount)
		writeError(w, http.StatusBadRequest, domain.ErrSameAccount.Error())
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
		s.writeTransferError(w, r, "source account unavailable", req.FromAccount, err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, "destination account unavailable", req.ToAccount, err)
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
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, "applying transfer failed", transfer.ID, err)
		return
	}

	s.log.InfoContext(ctx, "transfer recorded",
		"transfer-id", transfer.ID,
		"from-account", transfer.FromAccount,
		"to-account", transfer.ToAccount,
		"amount", transfer.Amount.Amount,
		"currency", transfer.Amount.Currency,
	)
	writeJSON(w, http.StatusCreated, transfer)
}

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, event, subject string, err error) {
	ctx := r.Context()

	if he, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, event, "subject", subject, "error", err)
		writeError(w, http.StatusConflict, he.Error())
		return
	}

	status := http.StatusInternalServerError
	message := "internal error"
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, domain.ErrAccountNotFound.Error()
	case errors.Is(err, domain.ErrCustomerNotFound):
		status, message = http.StatusNotFound, domain.ErrCustomerNotFound.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, domain.ErrAccountClosed.Error()
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, message = http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, domain.ErrCurrencyMismatch.Error()
	case errors.Is(err, domain.ErrSameAccount):
		status, message = http.StatusBadRequest, domain.ErrSameAccount.Error()
	case errors.Is(err, domain.ErrInvalidAmount):
		status, message = http.StatusBadRequest, domain.ErrInvalidAmount.Error()
	case errors.Is(err, domain.ErrUnknownCurrency):
		status, message = http.StatusBadRequest, domain.ErrUnknownCurrency.Error()
	}

	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, event, "subject", subject, "error", err)
	} else {
		s.log.WarnContext(ctx, event, "subject", subject, "error", err)
	}
	writeError(w, status, message)
}
