package api

import (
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
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := httptest.NewRecorder()
		body := `{"from_account":"acc-1001","to_account":"` + to + `","amount":10000,"currency":"eur","memo":"gift"}`
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		if tr.CreatedAt.IsZero() || tr.Memo != "gift" || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
		if got := s.store.RecentTransfers(to, 1); !reflect.DeepEqual(got, []domain.Transfer{tr}) {
			t.Fatalf("stored %+v, returned %+v", got, tr)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`, 404},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, 400},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`, 409},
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
