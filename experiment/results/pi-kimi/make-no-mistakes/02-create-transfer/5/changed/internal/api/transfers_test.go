package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"grumblewick/internal/domain"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	s.ServeHTTP(rec, req)
	return rec
}

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"eur","memo":"biscuits"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !uuidV4Pattern.MatchString(got.ID) {
		t.Errorf("transfer ID = %q, want a version 4 UUID", got.ID)
	}
	if got.FromAccount != "acc-1001" || got.ToAccount != "acc-1003" || got.Memo != "biscuits" {
		t.Errorf("transfer = %+v", got)
	}
	if got.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) {
		t.Errorf("amount = %+v", got.Amount)
	}
	if got.CreatedAt.IsZero() {
		t.Error("created_at is zero")
	}
	if got.Fee != nil || got.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v and settlement %v", got.Fee, got.SettlesOn)
	}

	from, _ := s.store.Balance("acc-1001")
	to, _ := s.store.Balance("acc-1003")
	if from.Amount != 120_000 || to.Amount != 13_910 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
	recent := s.store.RecentTransfers("acc-1001", 1)
	if len(recent) != 1 || recent[0].ID != got.ID {
		t.Errorf("recorded transfers = %+v", recent)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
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
	ids := make(map[string]bool)
	for range 2 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if ids[got.ID] {
			t.Fatalf("duplicate transfer ID %q", got.ID)
		}
		ids[got.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1006","to_account":"acc-1008","amount":1,"currency":"CHF"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, newTestServer(t), tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}
