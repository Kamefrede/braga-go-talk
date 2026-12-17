package api

import (
	"encoding/json/v2"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		body := `{"from_account":"acc-1001","to_account":"` + to + `","amount":10000,"currency":"EUR","memo":"rent"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or reused UUID %q", tr.ID)
		}
		previous = tr.ID
		if tr.CreatedAt.IsZero() || tr.Memo != "rent" || tr.Amount.Amount != 10000 || !reflect.DeepEqual(s.store.RecentTransfers(to, 1), []domain.Transfer{tr}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatalf("unexpected fee or settlement %+v", tr)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to, amount string
		status     int
	}{
		{"missing", "1", 404}, {"acc-1005", "1", 409}, {"acc-1006", "1", 409}, {"acc-1003", "999999", 409}, {"acc-1001", "1", 400}, {"acc-1002", "1", 400}, {"acc-1003", "0", 400}, {"acc-1003", "invalid", 400},
	} {
		body := `{"from_account":"acc-1001","to_account":"` + tc.to + `","currency":"EUR","amount":` + tc.amount + `}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Errorf("%s returned %d, want %d", body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
