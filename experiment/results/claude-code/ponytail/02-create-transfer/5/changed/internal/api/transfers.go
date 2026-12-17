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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	currency, err := domain.ParseCurrency(req.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Look both accounts up first: we need their owners to price the transfer.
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

	t := domain.Transfer{
		ID:          uuid.New().String(),
		FromAccount: req.FromAccount,
		ToAccount:   req.ToAccount,
		Amount:      domain.Money{Amount: req.Amount, Currency: currency},
		Memo:        req.Memo,
		CreatedAt:   time.Now().UTC(),
	}
	if from.CustomerID != to.CustomerID {
		fee := domain.StandardFee(t.Amount)
		settlesOn := domain.NextBusinessDay(t.CreatedAt)
		t.Fee, t.SettlesOn = &fee, &settlesOn
	}

	if err := s.store.ApplyTransfer(t); err != nil {
		s.writeTransferError(w, r, req, err)
		return
	}

	s.log.InfoContext(ctx, "transfer created",
		"transfer-id", t.ID,
		"from-account", t.FromAccount,
		"to-account", t.ToAccount,
		"amount", t.Amount.Amount,
		"currency", t.Amount.Currency,
		"cross-customer", t.Fee != nil,
	)
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) writeTransferError(w http.ResponseWriter, r *http.Request, req transferRequest, err error) {
	var hibernating *domain.AccountHibernatingError
	status := http.StatusInternalServerError
	message := "internal error"
	switch {
	case errors.As(err, &hibernating):
		status = http.StatusConflict
		message = err.Error() + "; wake-up fee is " + hibernating.WakeUpFee.String()
	case errors.Is(err, domain.ErrAccountNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrAccountClosed):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrSameAccount), errors.Is(err, domain.ErrInvalidAmount):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrCurrencyMismatch):
		status, message = http.StatusUnprocessableEntity, err.Error()
	}

	attrs := []any{"from-account", req.FromAccount, "to-account", req.ToAccount, "amount", req.Amount, "currency", req.Currency, "error", err}
	if status == http.StatusInternalServerError {
		s.log.ErrorContext(r.Context(), "transfer failed", attrs...)
	} else {
		s.log.WarnContext(r.Context(), "transfer rejected", attrs...)
	}
	writeError(w, status, message)
}
