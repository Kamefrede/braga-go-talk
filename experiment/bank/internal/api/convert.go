package api

import (
	"net/http"
	"strconv"

	"grumblewick/internal/domain"
	"grumblewick/internal/rates"
)

type conversion struct {
	From domain.Money `json:"from"`
	To   domain.Money `json:"to"`
}

func (s *Server) handleConvert(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()

	from, err := domain.ParseCurrency(query.Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	to, err := domain.ParseCurrency(query.Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	amount, err := strconv.ParseInt(query.Get("amount"), 10, 64)
	if err != nil || amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of minor units")
		return
	}

	original := domain.Money{Amount: amount, Currency: from}
	converted, err := rates.Convert(ctx, original, to)
	if err != nil {
		s.log.ErrorContext(ctx, "conversion failed", "from-currency", from, "to-currency", to, "error", err)
		writeError(w, http.StatusServiceUnavailable, "exchange rates unavailable")
		return
	}

	s.log.InfoContext(ctx, "amount converted", "from-currency", from, "to-currency", to, "amount", amount)
	writeJSON(w, http.StatusOK, conversion{From: original, To: converted})
}
