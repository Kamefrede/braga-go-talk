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

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransferSameCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR","memo":"biscuits"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "fee") || strings.Contains(rec.Body.String(), "settles_on") {
		t.Errorf("same-customer transfer has fee or settlement date: %s", rec.Body)
	}
	var tr domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(tr.ID); err != nil {
		t.Errorf("ID %q is not a UUID: %v", tr.ID, err)
	}
	if tr.Amount != (domain.Money{Amount: 1000, Currency: domain.EUR}) || tr.Memo != "biscuits" {
		t.Errorf("transfer = %+v", tr)
	}
	if bal, _ := s.store.Balance("acc-1003"); bal.Amount != 99_10 {
		t.Errorf("destination balance = %v", bal)
	}
}

func TestCreateTransferCrossCustomer(t *testing.T) {
	s := newTestServer(t)
	ids := map[string]bool{}
	for range 2 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":50000,"currency":"eur"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
			t.Fatal(err)
		}
		ids[tr.ID] = true
		if tr.Fee == nil || *tr.Fee != (domain.Money{Amount: 250, Currency: domain.EUR}) {
			t.Errorf("fee = %v", tr.Fee)
		}
		if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Errorf("settles_on = %v, created_at = %v", tr.SettlesOn, tr.CreatedAt)
		}
	}
	if len(ids) != 2 {
		t.Errorf("transfer IDs are not unique: %v", ids)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"bad json", `{`, http.StatusBadRequest},
		{"unknown field", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR","extra":1}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-9999","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1005","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":1000000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTransfer(t, newTestServer(t), tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestCreateTransferMethod(t *testing.T) {
	if rec := serve(t, newTestServer(t), http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}
