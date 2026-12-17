package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"grumblewick/internal/domain"
)

func createTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	s.ServeHTTP(rec, req)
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

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	before := time.Now().UTC()
	rec := createTransfer(t, s, `{
		"from_account":"acc-1001",
		"to_account":"acc-1003",
		"amount":5000,
		"currency":"EUR",
		"memo":"biscuits"
	}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	transfer := decodeTransfer(t, rec)
	parsedID, err := uuid.Parse(transfer.ID)
	if err != nil {
		t.Fatalf("transfer ID %q is not a UUID: %v", transfer.ID, err)
	}
	if parsedID.String() != transfer.ID || parsedID == uuid.Nil() {
		t.Errorf("transfer ID = %q, want a canonical non-nil UUID", transfer.ID)
	}
	if transfer.FromAccount != "acc-1001" || transfer.ToAccount != "acc-1003" {
		t.Errorf("accounts = %q -> %q", transfer.FromAccount, transfer.ToAccount)
	}
	if transfer.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) {
		t.Errorf("amount = %+v", transfer.Amount)
	}
	if transfer.Memo != "biscuits" {
		t.Errorf("memo = %q", transfer.Memo)
	}
	if transfer.CreatedAt.Before(before) || transfer.CreatedAt.After(time.Now().UTC()) {
		t.Errorf("created_at = %v", transfer.CreatedAt)
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer fee = %v, settles_on = %v; want both omitted", transfer.Fee, transfer.SettlesOn)
	}

	recorded := s.store.RecentTransfers("acc-1003", 1)
	if len(recorded) != 1 || recorded[0].ID != transfer.ID {
		t.Fatalf("recorded transfers = %+v", recorded)
	}
	fromBalance, _ := s.store.Balance("acc-1001")
	toBalance, _ := s.store.Balance("acc-1003")
	if fromBalance.Amount != 120000 || toBalance.Amount != 13910 {
		t.Errorf("balances after transfer = %v, %v", fromBalance, toBalance)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	var previousID string
	for range 2 {
		rec := createTransfer(t, s, `{
			"from_account":"acc-1001",
			"to_account":"acc-1008",
			"amount":10000,
			"currency":"eur"
		}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		transfer := decodeTransfer(t, rec)
		if _, err := uuid.Parse(transfer.ID); err != nil {
			t.Fatalf("transfer ID %q is not a UUID: %v", transfer.ID, err)
		}
		if transfer.ID == previousID {
			t.Fatalf("transfer ID %q was reused", transfer.ID)
		}
		previousID = transfer.ID

		wantFee := domain.StandardFee(transfer.Amount)
		if transfer.Fee == nil || *transfer.Fee != wantFee {
			t.Errorf("fee = %v, want %v", transfer.Fee, wantFee)
		}
		if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(domain.NextBusinessDay(transfer.CreatedAt)) {
			t.Errorf("settles_on = %v, want next business day after %v", transfer.SettlesOn, transfer.CreatedAt)
		}
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XXX"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1006","to_account":"acc-1008","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1004","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := createTransfer(t, newTestServer(t), tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, body = %s; want %d", rec.Code, rec.Body, tt.want)
			}
		})
	}
}
