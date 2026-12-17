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
	tests := []struct {
		name     string
		body     string
		wantFee  int64 // 0 means no fee
		feeIsSet bool
	}{
		{
			name: "same customer is free and settles immediately",
			body: `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR","memo":"biscuits"}`,
		},
		{
			name:     "different customers pay the standard fee",
			body:     `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"eur"}`,
			wantFee:  500,
			feeIsSet: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, newTestServer(t), tt.body)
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
			if got.CreatedAt.IsZero() {
				t.Error("CreatedAt is zero")
			}
			if !tt.feeIsSet {
				if got.Fee != nil || got.SettlesOn != nil {
					t.Errorf("Fee = %v, SettlesOn = %v, want both nil", got.Fee, got.SettlesOn)
				}
				return
			}
			if got.Fee == nil || got.Fee.Amount != tt.wantFee || got.Fee.Currency != domain.EUR {
				t.Errorf("Fee = %v, want %d EUR", got.Fee, tt.wantFee)
			}
			if want := domain.NextBusinessDay(got.CreatedAt); got.SettlesOn == nil || !got.SettlesOn.Equal(want) {
				t.Errorf("SettlesOn = %v, want %v", got.SettlesOn, want)
			}
		})
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	seen := make(map[string]bool)
	for range 5 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`)
		var got domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if seen[got.ID] {
			t.Fatalf("duplicate transfer ID %s", got.ID)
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
		{"malformed JSON", `{`, http.StatusBadRequest},
		{"unknown field", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR","x":1}`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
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

func TestCreateTransferRequiresPost(t *testing.T) {
	if rec := serve(t, newTestServer(t), http.MethodGet, "/transfers"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}
