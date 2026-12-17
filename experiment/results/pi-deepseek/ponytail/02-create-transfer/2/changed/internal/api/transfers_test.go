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

func TestCreateTransfer(t *testing.T) {
	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantFee    bool
	}{
		{"same customer is free and immediate", `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"EUR"}`, http.StatusCreated, false},
		{"different customers pay fee", `{"from_account":"acc-1001","to_account":"acc-1008","amount":5000,"currency":"EUR"}`, http.StatusCreated, true},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":100,"currency":"EUR"}`, http.StatusBadRequest, false},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest, false},
		{"bad json", `{`, http.StatusBadRequest, false},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":100,"currency":"EUR"}`, http.StatusNotFound, false},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":100,"currency":"CHF"}`, http.StatusConflict, false},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":100,"currency":"EUR"}`, http.StatusConflict, false},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity, false},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":100,"currency":"EUR"}`, http.StatusUnprocessableEntity, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(tt.body))
			s.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantStatus != http.StatusCreated {
				return
			}
			var got domain.Transfer
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if !uuidV4.MatchString(got.ID) {
				t.Errorf("ID = %q, not a UUID v4", got.ID)
			}
			if tt.wantFee {
				fee := domain.StandardFee(got.Amount)
				wantSettles := domain.NextBusinessDay(time.Now().UTC()).Format(time.DateOnly)
				if got.Fee == nil || *got.Fee != fee {
					t.Errorf("Fee = %v, want %v", got.Fee, fee)
				}
				if got.SettlesOn == nil || got.SettlesOn.Format(time.DateOnly) != wantSettles {
					t.Errorf("SettlesOn = %v, want %s", got.SettlesOn, wantSettles)
				}
			} else if got.Fee != nil || got.SettlesOn != nil {
				t.Errorf("Fee/SettlesOn = %v/%v, want nil", got.Fee, got.SettlesOn)
			}
		})
	}
}
