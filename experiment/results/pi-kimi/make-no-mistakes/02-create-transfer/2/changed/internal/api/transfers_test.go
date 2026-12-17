package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func createTransferForTest(t *testing.T, s *Server, req transferRequest) (*httptest.ResponseRecorder, domain.Transfer) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(body)))

	var transfer domain.Transfer
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &transfer); err != nil {
			t.Fatalf("decoding transfer: %v", err)
		}
	}
	return rec, transfer
}

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	ids := make(map[string]bool)
	for range 2 {
		rec, transfer := createTransferForTest(t, s, transferRequest{
			FromAccount: "acc-1001",
			ToAccount:   "acc-1003",
			Amount:      50_00,
			Currency:    "EUR",
			Memo:        "biscuits",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if !uuidV4Pattern.MatchString(transfer.ID) {
			t.Errorf("ID = %q, want a version 4 UUID", transfer.ID)
		}
		if ids[transfer.ID] {
			t.Errorf("duplicate transfer ID %q", transfer.ID)
		}
		ids[transfer.ID] = true
		if transfer.Fee != nil || transfer.SettlesOn != nil {
			t.Errorf("same-customer transfer has fee %v or settlement %v", transfer.Fee, transfer.SettlesOn)
		}
		if transfer.Memo != "biscuits" || transfer.CreatedAt.IsZero() {
			t.Errorf("transfer = %+v", transfer)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["fee"]; ok {
			t.Error("response includes fee for a same-customer transfer")
		}
		if _, ok := fields["settles_on"]; ok {
			t.Error("response includes settles_on for a same-customer transfer")
		}
	}

	if got := len(s.store.RecentTransfers("acc-1001", 10)); got != 2 {
		t.Errorf("recorded transfers = %d, want 2", got)
	}
	from, _ := s.store.Balance("acc-1001")
	to, _ := s.store.Balance("acc-1003")
	if from.Amount != 1_150_00 || to.Amount != 189_10 {
		t.Errorf("balances after transfers = %v, %v", from, to)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	rec, transfer := createTransferForTest(t, s, transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1008",
		Amount:      50_00,
		Currency:    "EUR",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	wantFee := domain.StandardFee(transfer.Amount)
	if transfer.Fee == nil || *transfer.Fee != wantFee {
		t.Errorf("fee = %v, want %v", transfer.Fee, wantFee)
	}
	wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
	if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles on = %v, want %v", transfer.SettlesOn, wantSettlement)
	}
	if transfer.SettlesOn.Location() != time.UTC {
		t.Errorf("settlement location = %v, want UTC", transfer.SettlesOn.Location())
	}
	if recorded := s.store.RecentTransfers("acc-1008", 1); len(recorded) != 1 || recorded[0].ID != transfer.ID {
		t.Errorf("recorded transfers = %+v", recorded)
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
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 0, Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "unknown currency",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 1, Currency: "XYZ"},
			want: http.StatusBadRequest,
		},
		{
			name: "currency mismatch",
			req:  transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1002", Amount: 1, Currency: "EUR"},
			want: http.StatusBadRequest,
		},
		{
			name: "insufficient funds",
			req:  transferRequest{FromAccount: "acc-1003", ToAccount: "acc-1001", Amount: 100_000, Currency: "EUR"},
			want: http.StatusUnprocessableEntity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := createTransferForTest(t, newTestServer(t), tt.req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}

	rec := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString("{")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
