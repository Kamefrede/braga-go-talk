package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	ids := map[string]bool{}
	for _, tc := range []struct {
		from, to, currency string
		external           bool
	}{
		{"acc-1001", "acc-1003", "EUR", false},
		{"acc-1007", "acc-1004", "USD", true},
	} {
		req := transferRequest{FromAccount: tc.from, ToAccount: tc.to, Amount: 10000, Currency: tc.currency, Memo: "test"}
		data, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", bytes.NewReader(data)))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || ids[got.ID] {
			t.Fatalf("invalid or duplicate ID %q", got.ID)
		}
		ids[got.ID] = true
		if got.CreatedAt.IsZero() || got.Memo != req.Memo || got.Amount.Amount != req.Amount || got.ToAccount != tc.to {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if tc.external {
			if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
				t.Fatalf("unexpected fee or settlement %+v", got)
			}
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Fatalf("unexpected optional fields %s", rec.Body)
		}
		if recent := s.store.RecentTransfers(tc.from, 1); !reflect.DeepEqual(recent, []domain.Transfer{got}) {
			t.Fatalf("recorded %+v, returned %+v", recent, got)
		}
	}
}

func TestRejectTransfer(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"from_account":"acc-1001","to_account":"acc-1003","currency":"EUR","amount":1} {}`, 400},
		{`{"from_account":"acc-1001","to_account":"acc-1002","currency":"EUR","amount":1}`, 400},
		{`{"from_account":"acc-1001","to_account":"missing","currency":"EUR","amount":1}`, 404},
		{`{"from_account":"acc-1001","to_account":"acc-1005","currency":"EUR","amount":1}`, 409},
		{`{"from_account":"acc-1001","to_account":"acc-1003","currency":"EUR","amount":999999}`, 409},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(tc.body)))
		if rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
