package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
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

	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(transfer.ID); err != nil {
		t.Errorf("transfer ID %q is not a UUID: %v", transfer.ID, err)
	}
	if transfer.FromAccount != "acc-1001" || transfer.ToAccount != "acc-1003" {
		t.Errorf("accounts = %q -> %q", transfer.FromAccount, transfer.ToAccount)
	}
	if transfer.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) || transfer.Memo != "biscuits" {
		t.Errorf("transfer = %+v", transfer)
	}
	if transfer.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v or settlement %v", transfer.Fee, transfer.SettlesOn)
	}

	stored := s.store.RecentTransfers("acc-1003", 1)
	if len(stored) != 1 || stored[0].ID != transfer.ID {
		t.Fatalf("stored transfers = %+v", stored)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	rec := createTransfer(t, s, `{
		"from_account":"acc-1001",
		"to_account":"acc-1008",
		"amount":10000,
		"currency":"EUR"
	}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	if transfer.Fee == nil || *transfer.Fee != domain.StandardFee(transfer.Amount) {
		t.Errorf("fee = %v, want standard fee", transfer.Fee)
	}
	if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(domain.NextBusinessDay(transfer.CreatedAt)) {
		t.Errorf("SettlesOn = %v, want next business day", transfer.SettlesOn)
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	seen := make(map[string]bool)
	for range 2 {
		rec := createTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var transfer domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
			t.Fatal(err)
		}
		if seen[transfer.ID] {
			t.Fatalf("duplicate transfer ID %q", transfer.ID)
		}
		seen[transfer.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XXX"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1006","to_account":"acc-1001","amount":1,"currency":"CHF"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := createTransfer(t, newTestServer(t), tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}
