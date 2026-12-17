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
	var previous string
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"acc-1003", 10000, 201}, {"acc-1008", 10000, 201},
		{"missing", 100, 404}, {"acc-1001", 100, 400}, {"acc-1002", 100, 400},
		{"acc-1003", 0, 400}, {"acc-1003", 999999, 409}, {"acc-1005", 100, 409}, {"acc-1006", 100, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"currency":"eur","amount":%d,"memo":"test"}`, tc.to, tc.amount)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Fatalf("%+v: got %d %s", tc, rec.Code, rec.Body)
		}
		if tc.status != 201 {
			continue
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		if tr.Memo != "test" || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if tc.to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
	if got := s.store.RecentTransfers("acc-1001", 10); len(got) != 2 || got[0].ID != previous {
		t.Fatalf("recorded transfers: %+v", got)
	}
}
