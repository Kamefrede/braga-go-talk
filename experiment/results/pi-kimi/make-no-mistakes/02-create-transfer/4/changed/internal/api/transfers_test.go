package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func postTransfer(t *testing.T, s *Server, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(body))
	s.ServeHTTP(rec, req)
	return rec
}

func transferBody(t *testing.T, req transferRequest) []byte {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	req := transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1003",
		Amount:      50_00,
		Currency:    "EUR",
		Memo:        "biscuits",
	}
	before := time.Now().UTC()
	rec := postTransfer(t, s, transferBody(t, req))
	after := time.Now().UTC()
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Transfer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !uuidV4Pattern.MatchString(got.ID) {
		t.Errorf("ID = %q, want a version 4 UUID", got.ID)
	}
	if got.FromAccount != req.FromAccount || got.ToAccount != req.ToAccount || got.Memo != req.Memo {
		t.Errorf("transfer = %+v", got)
	}
	wantAmount := domain.Money{Amount: req.Amount, Currency: domain.EUR}
	if got.Amount != wantAmount {
		t.Errorf("amount = %+v, want %+v", got.Amount, wantAmount)
	}
	if got.CreatedAt.Before(before) || got.CreatedAt.After(after) {
		t.Errorf("created_at = %v, want between %v and %v", got.CreatedAt, before, after)
	}
	if got.Fee != nil || got.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v and settlement %v", got.Fee, got.SettlesOn)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["fee"]; ok {
		t.Error("fee is present in same-customer response")
	}
	if _, ok := raw["settles_on"]; ok {
		t.Error("settles_on is present in same-customer response")
	}

	recent := s.store.RecentTransfers(req.FromAccount, 10)
	if len(recent) != 1 || !reflect.DeepEqual(recent[0], got) {
		t.Errorf("recorded transfers = %+v, response = %+v", recent, got)
	}
	from, _ := s.store.Balance(req.FromAccount)
	to, _ := s.store.Balance(req.ToAccount)
	if from.Amount != 1_200_00 || to.Amount != 139_10 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	req := transferRequest{
		FromAccount: "acc-1001",
		ToAccount:   "acc-1008",
		Amount:      100_00,
		Currency:    "eur",
	}
	rec := postTransfer(t, s, transferBody(t, req))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	wantFee := domain.StandardFee(got.Amount)
	if got.Fee == nil || *got.Fee != wantFee {
		t.Errorf("fee = %v, want %v", got.Fee, wantFee)
	}
	wantSettlement := domain.NextBusinessDay(got.CreatedAt)
	if got.SettlesOn == nil || !got.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles_on = %v, want %v", got.SettlesOn, wantSettlement)
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	req := transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 1, Currency: "EUR"}
	seen := make(map[string]struct{})
	for range 20 {
		rec := postTransfer(t, s, transferBody(t, req))
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if !uuidV4Pattern.MatchString(got.ID) {
			t.Fatalf("ID = %q, want a version 4 UUID", got.ID)
		}
		if _, exists := seen[got.ID]; exists {
			t.Fatalf("duplicate transfer ID %q", got.ID)
		}
		seen[got.ID] = struct{}{}
	}
}

func TestCreateTransferErrors(t *testing.T) {
	valid := transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 1, Currency: "EUR"}
	tests := []struct {
		name   string
		body   func(*testing.T) []byte
		status int
	}{
		{name: "malformed JSON", body: func(*testing.T) []byte { return []byte(`{"from_account":`) }, status: http.StatusBadRequest},
		{name: "unknown currency", body: func(t *testing.T) []byte {
			req := valid
			req.Currency = "XXX"
			return transferBody(t, req)
		}, status: http.StatusBadRequest},
		{name: "unknown source", body: func(t *testing.T) []byte {
			req := valid
			req.FromAccount = "acc-9999"
			return transferBody(t, req)
		}, status: http.StatusNotFound},
		{name: "unknown destination", body: func(t *testing.T) []byte {
			req := valid
			req.ToAccount = "acc-9999"
			return transferBody(t, req)
		}, status: http.StatusNotFound},
		{name: "same account", body: func(t *testing.T) []byte {
			req := valid
			req.ToAccount = req.FromAccount
			return transferBody(t, req)
		}, status: http.StatusBadRequest},
		{name: "invalid amount", body: func(t *testing.T) []byte {
			req := valid
			req.Amount = 0
			return transferBody(t, req)
		}, status: http.StatusBadRequest},
		{name: "currency mismatch", body: func(t *testing.T) []byte {
			req := valid
			req.Currency = "USD"
			return transferBody(t, req)
		}, status: http.StatusBadRequest},
		{name: "insufficient funds", body: func(t *testing.T) []byte {
			req := valid
			req.Amount = 1_000_000_00
			return transferBody(t, req)
		}, status: http.StatusConflict},
		{name: "closed account", body: func(t *testing.T) []byte {
			req := valid
			req.ToAccount = "acc-1006"
			return transferBody(t, req)
		}, status: http.StatusConflict},
		{name: "hibernating account", body: func(t *testing.T) []byte {
			req := valid
			req.ToAccount = "acc-1005"
			return transferBody(t, req)
		}, status: http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			rec := postTransfer(t, s, tt.body(t))
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.status, rec.Body)
			}
			if transfers := s.store.RecentTransfers(valid.FromAccount, 10); len(transfers) != 0 {
				t.Errorf("rejected transfer was recorded: %+v", transfers)
			}
		})
	}
}
