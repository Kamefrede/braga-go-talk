package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

func createTransfer(t *testing.T, s *Server, req transferRequest) *httptest.ResponseRecorder {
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
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	return transfer
}

func TestCreateTransferSameCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := createTransfer(t, s, transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1003",
		Amount:      50_00,
		Currency:    "EUR",
		Memo:        "biscuits",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	transfer := decodeTransfer(t, rec)
	if _, err := uuid.Parse(transfer.ID); err != nil {
		t.Errorf("ID = %q, want a UUID: %v", transfer.ID, err)
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee or settlement delay: %+v", transfer)
	}
	if transfer.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}
	if transfer.Memo != "biscuits" {
		t.Errorf("Memo = %q, want biscuits", transfer.Memo)
	}

	from, _ := s.store.Balance("acc-1001")
	to, _ := s.store.Balance("acc-1003")
	if from.Amount != 1_200_00 || to.Amount != 139_10 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
	recent := s.store.RecentTransfers("acc-1001", 1)
	if len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Errorf("stored transfers = %+v", recent)
	}
}

func TestCreateTransferDifferentCustomers(t *testing.T) {
	s := newTestServer(t)
	rec := createTransfer(t, s, transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1008",
		Amount:      100_00,
		Currency:    "eur",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	transfer := decodeTransfer(t, rec)
	if transfer.Amount.Currency != domain.EUR {
		t.Errorf("currency = %q, want EUR", transfer.Amount.Currency)
	}
	wantFee := domain.StandardFee(transfer.Amount)
	if transfer.Fee == nil || *transfer.Fee != wantFee {
		t.Errorf("Fee = %v, want %v", transfer.Fee, wantFee)
	}
	if transfer.SettlesOn == nil {
		t.Fatal("SettlesOn is nil")
	}
	wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
	if !transfer.SettlesOn.Equal(wantSettlement) {
		t.Errorf("SettlesOn = %v, want %v", transfer.SettlesOn, wantSettlement)
	}
	if transfer.SettlesOn.Location() != time.UTC {
		t.Errorf("settlement location = %v, want UTC", transfer.SettlesOn.Location())
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		req  transferRequest
		want int
	}{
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
			name: "currency mismatch",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1002", Amount: 1, Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "insufficient funds",
			req:  transferRequest{FromAccount: "acc-1003", ToAccount: "acc-1001", Amount: 1_000_00, Currency: "EUR"},
			want: http.StatusConflict,
		},
		{
			name: "unknown currency",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 1, Currency: "XXX"},
			want: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := createTransfer(t, newTestServer(t), tt.req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestCreateTransferRejectsMalformedJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(`{"from_account":`))
	newTestServer(t).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
