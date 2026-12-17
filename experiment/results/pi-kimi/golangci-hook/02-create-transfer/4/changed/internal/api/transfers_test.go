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
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	s.ServeHTTP(rec, req)
	return rec
}

func decodeTransfer(t *testing.T, rec *httptest.ResponseRecorder) domain.Transfer {
	t.Helper()
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	return transfer
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)

	t.Run("same customer", func(t *testing.T) {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"EUR","memo":"biscuits"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		transfer := decodeTransfer(t, rec)
		if _, err := uuid.Parse(transfer.ID); err != nil {
			t.Errorf("ID = %q, want a UUID: %v", transfer.ID, err)
		}
		if transfer.Fee != nil || transfer.SettlesOn != nil {
			t.Errorf("Fee = %v, SettlesOn = %v; want both omitted", transfer.Fee, transfer.SettlesOn)
		}
		if transfer.Memo != "biscuits" {
			t.Errorf("Memo = %q, want biscuits", transfer.Memo)
		}
		recent := s.store.RecentTransfers(transfer.FromAccount, 1)
		if len(recent) != 1 || recent[0].ID != transfer.ID {
			t.Errorf("stored transfers = %+v", recent)
		}
	})

	t.Run("different customers", func(t *testing.T) {
		rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":10000,"currency":"eur"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		transfer := decodeTransfer(t, rec)
		if _, err := uuid.Parse(transfer.ID); err != nil {
			t.Errorf("ID = %q, want a UUID: %v", transfer.ID, err)
		}
		wantFee := domain.StandardFee(transfer.Amount)
		if transfer.Fee == nil || *transfer.Fee != wantFee {
			t.Errorf("Fee = %v, want %v", transfer.Fee, wantFee)
		}
		wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
		if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(wantSettlement) {
			t.Errorf("SettlesOn = %v, want %v", transfer.SettlesOn, wantSettlement)
		}
	})
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XXX"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, newTestServer(t), tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}
