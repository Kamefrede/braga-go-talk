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
}

func TestCreateTransferOtherCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var tr domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
		t.Fatal(err)
	}
	if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) {
		t.Errorf("fee = %v", tr.Fee)
	}
	if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
		t.Errorf("settles_on = %v", tr.SettlesOn)
	}
}

func TestCreateTransferUniqueIDs(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 20 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		var tr domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&tr); err != nil {
			t.Fatal(err)
		}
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
		{"bad json", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XYZ"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-9999","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1005","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":999999,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, newTestServer(t), tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
	rec := serve(t, newTestServer(t), http.MethodGet, "/transfers")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d", rec.Code)
	}
}
