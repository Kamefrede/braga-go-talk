package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)

	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"EUR","memo":"rent"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(got.ID) {
		t.Errorf("id = %q, want UUID v4", got.ID)
	}
	if got.Fee != nil || got.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee=%v settles_on=%v", got.Fee, got.SettlesOn)
	}
	if got.Memo != "rent" || got.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) {
		t.Errorf("transfer = %+v", got)
	}
}

func TestCreateTransferCrossCustomer(t *testing.T) {
	s := newTestServer(t)

	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":10000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Fee == nil || *got.Fee != (domain.Money{Amount: 50, Currency: domain.EUR}) {
		t.Errorf("fee = %v, want 0.50 EUR", got.Fee)
	}
	if got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
		t.Errorf("settles_on = %v, want %v", got.SettlesOn, domain.NextBusinessDay(got.CreatedAt))
	}
	if got.SettlesOn != nil && got.SettlesOn.Weekday() == time.Saturday {
		t.Errorf("settles_on = %v, want a weekday", got.SettlesOn)
	}
}

func TestCreateTransferRejects(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"bad json", `{`, http.StatusBadRequest},
		{"bad currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusConflict},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"CHF"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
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
