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
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"eur","memo":"biscuits"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "fee") || strings.Contains(rec.Body.String(), "settles_on") {
		t.Errorf("same-customer transfer has fee or settlement date: %s", rec.Body)
	}
	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(got.ID); err != nil {
		t.Errorf("ID %q is not a UUID: %v", got.ID, err)
	}
	if got.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) || got.Memo != "biscuits" || got.CreatedAt.IsZero() {
		t.Errorf("transfer = %+v", got)
	}
	if b, _ := s.store.Balance("acc-1003"); b.Amount != 139_10 {
		t.Errorf("destination balance = %v", b)
	}
}

func TestCreateTransferOtherCustomer(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Fee == nil || *got.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
		t.Errorf("fee = %v", got.Fee)
	}
	if got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
		t.Errorf("settles_on = %v, created_at = %v", got.SettlesOn, got.CreatedAt)
	}
}

func TestCreateTransferUniqueIDs(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 5 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		var got domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if seen[got.ID] {
			t.Fatalf("duplicate ID %s", got.ID)
		}
		seen[got.ID] = true
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed", `{`, http.StatusBadRequest},
		{"unknown field", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR","x":1}`, http.StatusBadRequest},
		{"trailing data", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"bad currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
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
	rec := serve(t, newTestServer(t), http.MethodGet, "/transfers")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost {
		t.Errorf("status = %d, Allow = %q", rec.Code, rec.Header().Get("Allow"))
	}
}
