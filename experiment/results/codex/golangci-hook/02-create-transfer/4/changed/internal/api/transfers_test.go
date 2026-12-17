package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	post := func(to string, amount int) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR","memo":"test"}`, to, amount)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		return rec
	}
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400}, {"acc-1003", 999999, 409},
	} {
		if rec := post(tc.to, tc.amount); rec.Code != tc.status {
			t.Errorf("%+v got %d", tc, rec.Code)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := post(to, 10000)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(tr.ID); err != nil || id == uuid.Nil() || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.Memo != "test" || tr.Amount.Amount != 10000 || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
}
