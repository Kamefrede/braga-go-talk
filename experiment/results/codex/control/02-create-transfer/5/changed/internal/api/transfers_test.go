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
	seen := map[string]bool{}
	for _, tc := range []struct {
		to     string
		status int
	}{
		{"acc-1003", 201}, {"acc-1008", 201}, {"acc-1001", 400}, {"acc-1002", 400}, {"missing", 404}, {"acc-1005", 409}, {"acc-1006", 409},
	} {
		body := `{"from_account":"acc-1001","to_account":"` + tc.to + `","amount":10000,"currency":"EUR","memo":"test"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Fatalf("%s: got %d %s", tc.to, rec.Code, rec.Body)
		}
		if tc.status != 201 {
			continue
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || seen[tr.ID] {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		seen[tr.ID] = true
		if tr.Memo != "test" || tr.CreatedAt.IsZero() || !reflect.DeepEqual(s.store.RecentTransfers(tc.to, 1), []domain.Transfer{tr}) {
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
	if got := len(s.store.RecentTransfers("acc-1001", 10)); got != 2 {
		t.Fatalf("recorded %d transfers", got)
	}
}
