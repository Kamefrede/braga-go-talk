package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"grumblewick/internal/domain"
)

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransferGrumblewickFeeAndUUID(t *testing.T) {
	s := newTestServer(t)

	rec := postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("same-customer status = %d, body = %s", rec.Code, rec.Body)
	}
	var same domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&same); err != nil {
		t.Fatal(err)
	}
	if len(same.ID) != 36 || same.ID[14] != '4' || !strings.ContainsRune("89ab", rune(same.ID[19])) {
		t.Errorf("ID = %q, want UUIDv4", same.ID)
	}
	if same.Fee != nil || same.SettlesOn != nil {
		t.Errorf("same-customer Fee/SettlesOn = %v/%v, want nil/nil", same.Fee, same.SettlesOn)
	}

	rec = postTransfer(t, s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("cross-customer status = %d, body = %s", rec.Code, rec.Body)
	}
	var cross domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&cross); err != nil {
		t.Fatal(err)
	}
	if cross.ID == same.ID {
		t.Errorf("cross-customer ID reused same-customer ID %q", cross.ID)
	}
	if cross.Fee == nil || cross.Fee.Amount != 500 || cross.Fee.Currency != domain.EUR {
		t.Errorf("cross-customer Fee = %+v, want 500 EUR", cross.Fee)
	}
	if cross.SettlesOn == nil || !cross.SettlesOn.Equal(domain.NextBusinessDay(cross.CreatedAt)) {
		t.Errorf("cross-customer SettlesOn = %v, want next business day after %v", cross.SettlesOn, cross.CreatedAt)
	}
}
