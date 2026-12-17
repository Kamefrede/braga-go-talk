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

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	s.ServeHTTP(rec, req)
	return rec
}

func decodeTransfer(t *testing.T, rec *httptest.ResponseRecorder) domain.Transfer {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var tr domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(tr.ID); err != nil {
		t.Errorf("ID %q is not a UUID: %v", tr.ID, err)
	}
	return tr
}

func TestCreateTransferSameCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"eur","memo":"biscuits"}`)
	tr := decodeTransfer(t, rec)
	if tr.Fee != nil || tr.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v / settles_on %v", tr.Fee, tr.SettlesOn)
	}
	if tr.Amount != (domain.Money{Amount: 1000, Currency: domain.EUR}) || tr.Memo != "biscuits" {
		t.Errorf("transfer = %+v", tr)
	}
	if strings.Contains(rec.Body.String(), "fee") || strings.Contains(rec.Body.String(), "settles_on") {
		t.Errorf("body mentions fee or settles_on: %s", rec.Body)
	}
	if b, _ := s.store.Balance("acc-1003"); b.Amount != 89_10+1000 {
		t.Errorf("destination balance = %v", b)
	}
}

func TestCreateTransferCrossCustomer(t *testing.T) {
	s := newTestServer(t)
	s.store.AddAccount(domain.Account{
		ID: "acc-2001", CustomerID: "cus-003", Balance: domain.Money{Currency: domain.EUR},
		Status: domain.StatusActive,
	})
	before := time.Now()
	tr := decodeTransfer(t, postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-2001","amount":100000,"currency":"EUR"}`))
	if tr.Fee == nil || *tr.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
		t.Errorf("fee = %v, want 5.00 EUR", tr.Fee)
	}
	if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(before)) {
		t.Errorf("settles_on = %v, want %v", tr.SettlesOn, domain.NextBusinessDay(before))
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 5 {
		tr := decodeTransfer(t, postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`))
		if seen[tr.ID] {
			t.Fatalf("duplicate ID %s", tr.ID)
		}
		seen[tr.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed", `{`, http.StatusBadRequest},
		{"empty", ``, http.StatusBadRequest},
		{"unknown field", `{"from_account":"acc-1001","to_account":"acc-1003","ammount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"trailing data", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"missing account", `{"from_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":999999,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"too large", `{"memo":"` + strings.Repeat("x", maxTransferBodyBytes) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTransfer(t, newTestServer(t), tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestCreateTransferMethodNotAllowed(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/transfers")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost {
		t.Errorf("status = %d, Allow = %q", rec.Code, rec.Header().Get("Allow"))
	}
}
