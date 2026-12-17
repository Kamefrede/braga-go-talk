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
		writeError(w, http.StatusBadRequest, "invalid request body")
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
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, "source account unavailable", err)
		return
	}
	to, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, "destination account unavailable", err)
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
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, "transfer rejected", err)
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

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, message string, err error) {
	ctx := r.Context()

	if hib, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		s.log.WarnContext(ctx, message,
			"account-id", hib.AccountID,
			"hibernating-since", hib.Since,
			"wake-up-fee", hib.WakeUpFee,
			"error", err,
		)
		writeError(w, http.StatusConflict, "account is hibernating")
		return
	}

	status := http.StatusInternalServerError
	response := "internal error"
	switch {
	case errors.Is(err, domain.ErrAccountNotFound):
		status, response = http.StatusNotFound, "account not found"
	case errors.Is(err, domain.ErrCustomerNotFound):
		status, response = http.StatusNotFound, "customer not found"
	case errors.Is(err, domain.ErrAccountClosed):
		status, response = http.StatusConflict, "account closed"
	case errors.Is(err, domain.ErrSameAccount):
		status, response = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInvalidAmount):
		status, response = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrUnknownCurrency):
		status, response = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrCurrencyMismatch):
		status, response = http.StatusUnprocessableEntity, "currency mismatch"
	case errors.Is(err, domain.ErrInsufficientFunds):
		status, response = http.StatusUnprocessableEntity, "insufficient funds"
	}

	if status >= http.StatusInternalServerError {
		s.log.ErrorContext(ctx, message, "error", err)
	} else {
		s.log.WarnContext(ctx, message, "error", err)
	}
	writeError(w, status, response)
}
