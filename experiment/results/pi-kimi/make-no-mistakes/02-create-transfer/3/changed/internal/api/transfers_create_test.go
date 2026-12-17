package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"grumblewick/internal/domain"
)

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
	s.ServeHTTP(rec, req)
	return rec
}

func decodeTransferResponse(t *testing.T, rec *httptest.ResponseRecorder) domain.Transfer {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body)
	}
	var transfer domain.Transfer
	if err := json.Unmarshal(rec.Body.Bytes(), &transfer); err != nil {
		t.Fatalf("decoding transfer response: %v", err)
	}
	return transfer
}

func requireCanonicalUUIDv4(t *testing.T, id string) {
	t.Helper()
	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("transfer ID %q is not a UUID: %v", id, err)
	}
	if parsed.String() != id || parsed.Version() != 4 || parsed.Variant() != uuid.RFC4122 {
		t.Errorf("transfer ID %q is not a canonical RFC 4122 UUIDv4", id)
	}
}

func TestCreateTransferWithinCustomerSettlesImmediately(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{
		"from_account":"acc-1001",
		"to_account":"acc-1003",
		"amount":5000,
		"currency":"eur",
		"memo":"biscuits"
	}`)
	transfer := decodeTransferResponse(t, rec)

	requireCanonicalUUIDv4(t, transfer.ID)
	if transfer.FromAccount != "acc-1001" || transfer.ToAccount != "acc-1003" {
		t.Errorf("transfer accounts = %q -> %q", transfer.FromAccount, transfer.ToAccount)
	}
	if transfer.Amount != (domain.Money{Amount: 5000, Currency: domain.EUR}) || transfer.Memo != "biscuits" {
		t.Errorf("transfer amount or memo = %+v, %q", transfer.Amount, transfer.Memo)
	}
	if transfer.CreatedAt.IsZero() {
		t.Error("transfer CreatedAt is zero")
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer fee = %v, settles on = %v; want both nil", transfer.Fee, transfer.SettlesOn)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"fee", "settles_on"} {
		if _, present := fields[field]; present {
			t.Errorf("same-customer response unexpectedly contains %q", field)
		}
	}

	recent := s.store.RecentTransfers("acc-1003", 1)
	if len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Fatalf("recorded transfers = %+v, want transfer %q", recent, transfer.ID)
	}
	from, err := s.store.Balance("acc-1001")
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.store.Balance("acc-1003")
	if err != nil {
		t.Fatal(err)
	}
	if from.Amount != 120_000 || to.Amount != 13_910 {
		t.Errorf("balances after transfer = %v and %v", from, to)
	}
}

func TestCreateTransferBetweenCustomersAddsFeeAndSettlement(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{
		"from_account":"acc-1007",
		"to_account":"acc-1004",
		"amount":10000,
		"currency":"USD"
	}`)
	transfer := decodeTransferResponse(t, rec)

	requireCanonicalUUIDv4(t, transfer.ID)
	if transfer.Fee == nil {
		t.Fatal("cross-customer transfer has no fee")
	}
	wantFee := domain.StandardFee(transfer.Amount)
	if *transfer.Fee != wantFee {
		t.Errorf("fee = %+v, want %+v", *transfer.Fee, wantFee)
	}
	if transfer.SettlesOn == nil {
		t.Fatal("cross-customer transfer has no settlement date")
	}
	wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
	if !transfer.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles on = %s, want %s", transfer.SettlesOn, wantSettlement)
	}
	if transfer.SettlesOn.Location() != time.UTC || transfer.SettlesOn.Hour() != 0 || transfer.SettlesOn.Minute() != 0 || transfer.SettlesOn.Second() != 0 || transfer.SettlesOn.Nanosecond() != 0 {
		t.Errorf("settlement is not midnight UTC: %s", transfer.SettlesOn)
	}

	recent := s.store.RecentTransfers("acc-1004", 1)
	if len(recent) != 1 || recent[0].Fee == nil || *recent[0].Fee != wantFee || recent[0].SettlesOn == nil || !recent[0].SettlesOn.Equal(wantSettlement) {
		t.Errorf("recorded transfer does not retain fee and settlement: %+v", recent)
	}
}

func TestCreateTransferIDsAreUnique(t *testing.T) {
	s := newTestServer(t)
	const body = `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"}`
	first := decodeTransferResponse(t, postTransfer(t, s, body))
	second := decodeTransferResponse(t, postTransfer(t, s, body))
	requireCanonicalUUIDv4(t, first.ID)
	requireCanonicalUUIDv4(t, second.ID)
	if first.ID == second.ID {
		t.Errorf("two transfers have the same ID %q", first.ID)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`, http.StatusBadRequest},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"hibernating account", `{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"USD"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":8911,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			rec := postTransfer(t, s, tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
			if recent := s.store.RecentTransfers("acc-1001", 1); len(recent) != 0 {
				t.Errorf("failed transfer was recorded: %+v", recent)
			}
		})
	}
}
