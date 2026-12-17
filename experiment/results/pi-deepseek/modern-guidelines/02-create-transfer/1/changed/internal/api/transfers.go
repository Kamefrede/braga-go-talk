package api

import (
	"encoding/json/v2"
	"errors"
	"io"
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

	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.log.WarnContext(ctx, "reading transfer request failed", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var req transferRequest
	if err := json.Unmarshal(body, &req); err != nil {
		s.log.WarnContext(ctx, "invalid transfer request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FromAccount == "" || req.ToAccount == "" {
		writeError(w, http.StatusBadRequest, "from_account and to_account are required")
		return
	}

	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		s.log.WarnContext(ctx, "invalid transfer currency", "currency", req.Currency, "error", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, domain.ErrInvalidAmount.Error())
		return
	}

	fromAccount, err := s.store.Account(req.FromAccount)
	if err != nil {
		s.writeTransferError(w, r, req.FromAccount, req.ToAccount, err)
		return
	}
	toAccount, err := s.store.Account(req.ToAccount)
	if err != nil {
		s.writeTransferError(w, r, req.FromAccount, req.ToAccount, err)
		return
	}

	now := time.Now().UTC()
	transfer := domain.Transfer{
		ID:          uuid.NewV4().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   now,
	}
	if fromAccount.CustomerID != toAccount.CustomerID {
		transfer.Fee = new(domain.StandardFee(transfer.Amount))
		transfer.SettlesOn = new(domain.NextBusinessDay(now))
	}

	if err := s.store.ApplyTransfer(transfer); err != nil {
		s.writeTransferError(w, r, req.FromAccount, req.ToAccount, err)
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

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, from, to string, err error) {
	ctx := r.Context()

	var status int
	var message string
	if hibernating, ok := errors.AsType[*domain.AccountHibernatingError](err); ok {
		status, message = http.StatusConflict, hibernating.Error()
	} else {
		switch {
		case errors.Is(err, domain.ErrAccountNotFound):
			status, message = http.StatusNotFound, "account not found"
		case errors.Is(err, domain.ErrAccountClosed):
			status, message = http.StatusConflict, domain.ErrAccountClosed.Error()
		case errors.Is(err, domain.ErrInsufficientFunds):
			status, message = http.StatusUnprocessableEntity, domain.ErrInsufficientFunds.Error()
		case errors.Is(err, domain.ErrCurrencyMismatch):
			status, message = http.StatusBadRequest, domain.ErrCurrencyMismatch.Error()
		case errors.Is(err, domain.ErrSameAccount):
			status, message = http.StatusBadRequest, domain.ErrSameAccount.Error()
		case errors.Is(err, domain.ErrInvalidAmount):
			status, message = http.StatusBadRequest, domain.ErrInvalidAmount.Error()
		case errors.Is(err, domain.ErrUnknownCurrency):
			status, message = http.StatusBadRequest, domain.ErrUnknownCurrency.Error()
		case errors.Is(err, domain.ErrCustomerNotFound):
			status, message = http.StatusNotFound, "customer not found"
		default:
			s.log.ErrorContext(ctx, "recording transfer failed", "from-account", from, "to-account", to, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	s.log.WarnContext(ctx, "transfer rejected",
		"from-account", from,
		"to-account", to,
		"status", status,
		"error", err,
	)
	writeError(w, status, message)
}
