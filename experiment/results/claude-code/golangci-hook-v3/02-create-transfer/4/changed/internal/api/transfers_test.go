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
		name          string
		body          string
		crossCustomer bool
	}{
		{"same customer", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR","memo":"biscuits"}`, false},
		{"different customers", `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"eur"}`, true},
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
				t.Errorf("id %q is not a UUID: %v", got.ID, err)
			}
			if got.Amount.Currency != domain.EUR {
				t.Errorf("currency = %q", got.Amount.Currency)
			}
			if !tt.crossCustomer {
				if got.Fee != nil || got.SettlesOn != nil {
					t.Errorf("fee = %v, settles on = %v; want both absent", got.Fee, got.SettlesOn)
				}
				return
			}
			if want := domain.StandardFee(got.Amount); got.Fee == nil || *got.Fee != want {
				t.Errorf("fee = %v, want %v", got.Fee, want)
			}
			if want := domain.NextBusinessDay(got.CreatedAt); got.SettlesOn == nil || !got.SettlesOn.Equal(want) {
				t.Errorf("settles on = %v, want %v", got.SettlesOn, want)
			}
		})
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for range 5 {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`)
		var got domain.Transfer
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if seen[got.ID] {
			t.Fatalf("duplicate id %s", got.ID)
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
		{"malformed json", `{`, http.StatusBadRequest},
		{"missing account", `{"to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"zero amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XYZ"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-9999","to_account":"acc-1003","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1008","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":999999,"currency":"EUR"}`, http.StatusUnprocessableEntity},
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
