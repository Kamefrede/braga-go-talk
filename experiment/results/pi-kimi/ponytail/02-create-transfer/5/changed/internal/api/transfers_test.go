package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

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
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body = %s", rec.Code, rec.Body)
	}
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	return transfer
}

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	transfer := decodeTransfer(t, postTransfer(t, s, `{
		"from_account":"acc-1001", "to_account":"acc-1003",
		"amount":5000, "currency":"EUR", "memo":"lunch"
	}`))

	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidV4.MatchString(transfer.ID) {
		t.Errorf("ID = %q, want a version-4 UUID", transfer.ID)
	}
	if transfer.Memo != "lunch" || transfer.CreatedAt.IsZero() {
		t.Errorf("transfer = %+v", transfer)
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v or settlement %v", transfer.Fee, transfer.SettlesOn)
	}
	recent := s.store.RecentTransfers(transfer.ToAccount, 1)
	if len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Errorf("recorded transfers = %+v", recent)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	transfer := decodeTransfer(t, postTransfer(t, s, `{
		"from_account":"acc-1001", "to_account":"acc-1008",
		"amount":10000, "currency":"EUR"
	}`))

	if transfer.Fee == nil || *transfer.Fee != domain.StandardFee(transfer.Amount) {
		t.Errorf("fee = %v, want standard fee", transfer.Fee)
	}
	wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
	if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles_on = %v, want %v", transfer.SettlesOn, wantSettlement)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XXX"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusConflict},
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
