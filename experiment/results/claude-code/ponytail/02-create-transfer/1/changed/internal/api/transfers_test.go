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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		name, body string
		wantFee    bool
	}{
		{"same customer", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR"}`, false},
		{"other customer", `{"from_account":"acc-1001","to_account":"acc-1008","amount":1000,"currency":"EUR"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, s, tt.body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
			var got domain.Transfer
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if _, err := uuid.Parse(got.ID); err != nil {
				t.Errorf("ID %q is not a UUID: %v", got.ID, err)
			}
			if (got.Fee != nil) != tt.wantFee || (got.SettlesOn != nil) != tt.wantFee {
				t.Errorf("fee = %v, settles_on = %v, want present = %v", got.Fee, got.SettlesOn, tt.wantFee)
			}
			if tt.wantFee && *got.Fee != domain.StandardFee(got.Amount) {
				t.Errorf("fee = %v", *got.Fee)
			}
		})
	}
}

func TestCreateTransferErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		body string
		want int
	}{
		{`not json`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{`{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{`{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{`{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		if rec := postTransfer(t, s, tt.body); rec.Code != tt.want {
			t.Errorf("POST %s status = %d, want %d (%s)", tt.body, rec.Code, tt.want, rec.Body)
		}
	}
	if rec := serve(t, s, http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", rec.Code)
	}
}
