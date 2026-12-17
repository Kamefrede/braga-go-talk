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
	tr := decodeTransfer(t, postTransfer(t, s,
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"eur","memo":"biscuits"}`))
	if tr.Fee != nil || tr.SettlesOn != nil {
		t.Errorf("fee = %v, settles_on = %v, want neither", tr.Fee, tr.SettlesOn)
	}
	if tr.Amount != (domain.Money{Amount: 1000, Currency: domain.EUR}) || tr.Memo != "biscuits" {
		t.Errorf("transfer = %+v", tr)
	}
	if got, _ := s.store.Balance("acc-1003"); got.Amount != 89_10+1000 {
		t.Errorf("destination balance = %v", got)
	}
}

func TestCreateTransferOtherCustomer(t *testing.T) {
	s := newTestServer(t)
	tr := decodeTransfer(t, postTransfer(t, s,
		`{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`))
	if tr.Fee == nil || *tr.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
		t.Errorf("fee = %v, want 5.00 EUR", tr.Fee)
	}
	if tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
		t.Errorf("settles_on = %v, created_at = %v", tr.SettlesOn, tr.CreatedAt)
	}
}

func TestCreateTransferUniqueIDs(t *testing.T) {
	s := newTestServer(t)
	body := `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`
	a := decodeTransfer(t, postTransfer(t, s, body))
	b := decodeTransfer(t, postTransfer(t, s, body))
	if a.ID == b.ID {
		t.Errorf("both transfers got ID %s", a.ID)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed JSON", `{`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-9999","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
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

func TestCreateTransferRejectsGet(t *testing.T) {
	if rec := serve(t, newTestServer(t), http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}
