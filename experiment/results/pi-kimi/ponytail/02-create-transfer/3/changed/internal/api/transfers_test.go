package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	tests := []struct {
		name          string
		to            string
		crossCustomer bool
	}{
		{name: "same customer", to: "acc-1003"},
		{name: "different customer", to: "acc-1008", crossCustomer: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			body := `{"from_account":"acc-1001","to_account":"` + tt.to + `","amount":10000,"currency":"EUR","memo":"test"}`
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}

			var transfer domain.Transfer
			if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
				t.Fatal(err)
			}
			if !uuid.MatchString(transfer.ID) {
				t.Errorf("ID = %q, want UUIDv4", transfer.ID)
			}
			if tt.crossCustomer {
				wantFee := domain.StandardFee(transfer.Amount)
				wantSettlement := domain.NextBusinessDay(transfer.CreatedAt)
				if transfer.Fee == nil || *transfer.Fee != wantFee {
					t.Errorf("Fee = %v, want %v", transfer.Fee, wantFee)
				}
				if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(wantSettlement) {
					t.Errorf("SettlesOn = %v, want %v", transfer.SettlesOn, wantSettlement)
				}
			} else if transfer.Fee != nil || transfer.SettlesOn != nil {
				t.Errorf("same-customer transfer has Fee = %v, SettlesOn = %v", transfer.Fee, transfer.SettlesOn)
			}

			recorded := s.store.RecentTransfers("acc-1001", 1)
			if len(recorded) != 1 || !reflect.DeepEqual(recorded[0], transfer) {
				t.Errorf("recorded transfers = %+v, want %+v", recorded, transfer)
			}
		})
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "invalid JSON", body: `{`, want: http.StatusBadRequest},
		{name: "unknown account", body: `{"from_account":"missing","to_account":"acc-1003","amount":1,"currency":"EUR"}`, want: http.StatusNotFound},
		{name: "same account", body: `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, want: http.StatusBadRequest},
		{name: "invalid amount", body: `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, want: http.StatusBadRequest},
		{name: "currency mismatch", body: `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"USD"}`, want: http.StatusBadRequest},
		{name: "insufficient funds", body: `{"from_account":"acc-1001","to_account":"acc-1003","amount":99999999,"currency":"EUR"}`, want: http.StatusUnprocessableEntity},
		{name: "closed account", body: `{"from_account":"acc-1006","to_account":"acc-1003","amount":1,"currency":"EUR"}`, want: http.StatusConflict},
		{name: "hibernating account", body: `{"from_account":"acc-1005","to_account":"acc-1003","amount":1,"currency":"EUR"}`, want: http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestServer(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(tt.body)))
			if rec.Code != tt.want {
				t.Errorf("status = %d, body = %s; want %d", rec.Code, rec.Body, tt.want)
			}
		})
	}
}
