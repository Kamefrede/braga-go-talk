package api

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransferSameCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"eur","memo":"biscuits"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "fee") || strings.Contains(rec.Body.String(), "settles_on") {
		t.Errorf("same-customer transfer has fee or settlement date: %s", rec.Body)
	}
	var tr domain.Transfer
	if err := json.UnmarshalRead(rec.Body, &tr); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(tr.ID); err != nil {
		t.Errorf("ID %q is not a UUID: %v", tr.ID, err)
	}
	if tr.Amount != (domain.Money{Amount: 1000, Currency: domain.EUR}) || tr.Memo != "biscuits" {
		t.Errorf("transfer = %+v", tr)
	}
	if b, _ := s.store.Balance("acc-1003"); b.Amount != 89_10+1000 {
		t.Errorf("destination balance = %v", b)
	}
}

func TestCreateTransferOtherCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var tr domain.Transfer
	if err := json.UnmarshalRead(rec.Body, &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Fee == nil || *tr.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
		t.Errorf("fee = %v, want 5.00 EUR", tr.Fee)
	}
	if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
		t.Errorf("settles on = %v, created at %v", tr.SettlesOn, tr.CreatedAt)
	}
}

func TestCreateTransferUniqueIDs(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 5 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		var tr domain.Transfer
		if err := json.UnmarshalRead(rec.Body, &tr); err != nil {
			t.Fatal(err)
		}
		if seen[tr.ID] {
			t.Fatalf("duplicate transfer ID %s", tr.ID)
		}
		seen[tr.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		name, body string
		want       int
	}{
		{"malformed", `{`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-9999","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1008","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":1000000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTransfer(t, s, tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
	if rec := serve(t, s, http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /transfers status = %d, want 405", rec.Code)
	}
}
