package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"grumblewick/internal/domain"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func serveTransferRequest(t *testing.T, s *Server, req transferRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(body)))
	return rec
}

func decodeTransfer(t *testing.T, rec *httptest.ResponseRecorder) domain.Transfer {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	return transfer
}

func TestCreateTransferSameCustomer(t *testing.T) {
	s := newTestServer(t)
	req := transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1003",
		Amount:      50_00,
		Currency:    "EUR",
		Memo:        "biscuits",
	}

	transfer := decodeTransfer(t, serveTransferRequest(t, s, req))
	if !uuidV4Pattern.MatchString(transfer.ID) {
		t.Errorf("transfer ID = %q, want a version 4 UUID", transfer.ID)
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v and settlement %v", transfer.Fee, transfer.SettlesOn)
	}
	if transfer.CreatedAt.IsZero() || transfer.Memo != req.Memo {
		t.Errorf("transfer = %+v", transfer)
	}

	from, _ := s.store.Balance(req.FromAccount)
	to, _ := s.store.Balance(req.ToAccount)
	if from.Amount != 1_200_00 || to.Amount != 139_10 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
	recent := s.store.RecentTransfers(req.FromAccount, 1)
	if len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Errorf("recorded transfers = %+v", recent)
	}

	second := decodeTransfer(t, serveTransferRequest(t, s, req))
	if second.ID == transfer.ID {
		t.Errorf("transfer ID was reused: %q", second.ID)
	}
}

func TestCreateTransferDifferentCustomers(t *testing.T) {
	s := newTestServer(t)
	req := transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1008",
		Amount:      100_00,
		Currency:    "EUR",
	}

	transfer := decodeTransfer(t, serveTransferRequest(t, s, req))
	if transfer.Fee == nil {
		t.Fatal("cross-customer transfer has no fee")
	}
	wantFee := domain.StandardFee(transfer.Amount)
	if *transfer.Fee != wantFee {
		t.Errorf("fee = %v, want %v", *transfer.Fee, wantFee)
	}
	if transfer.SettlesOn == nil {
		t.Fatal("cross-customer transfer has no settlement date")
	}
	wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
	if !transfer.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles on = %v, want %v", *transfer.SettlesOn, wantSettlement)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		req  transferRequest
		want int
	}{
		{
			name: "same account",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1001", Amount: 1, Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "invalid amount",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "unknown account",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-9999", Amount: 1, Currency: "EUR"},
			want: http.StatusNotFound,
		},
		{
			name: "closed account",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1006", Amount: 1, Currency: "EUR"},
			want: http.StatusConflict,
		},
		{
			name: "hibernating account",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1005", Amount: 1, Currency: "EUR"},
			want: http.StatusConflict,
		},
		{
			name: "currency mismatch",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1002", Amount: 1, Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "unknown currency",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 1, Currency: "XXX"},
			want: http.StatusBadRequest,
		},
		{
			name: "insufficient funds",
			req:  transferRequest{FromAccount: "acc-1003", ToAccount: "acc-1001", Amount: 1_000_00, Currency: "EUR"},
			want: http.StatusUnprocessableEntity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveTransferRequest(t, newTestServer(t), tt.req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, body = %s; want %d", rec.Code, rec.Body, tt.want)
			}
		})
	}

	rec := httptest.NewRecorder()
	s := newTestServer(t)
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString("{")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
