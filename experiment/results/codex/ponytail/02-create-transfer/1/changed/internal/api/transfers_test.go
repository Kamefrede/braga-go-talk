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
	var lastID string
	for _, tc := range []struct {
		to     string
		status int
	}{
		{"acc-1003", 201}, {"acc-1008", 201}, {"missing", 404}, {"acc-1005", 409}, {"acc-1006", 409}, {"acc-1001", 400}, {"acc-1002", 400},
	} {
		body := `{"from_account":"acc-1001","to_account":"` + tc.to + `","amount":10000,"currency":"eur","memo":"test"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.to, rec.Code, rec.Body)
		}
		if tc.status != 201 {
			continue
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == lastID {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		lastID = got.ID
		if got.Memo != "test" || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) || got.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if tc.to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Fatal(rec.Body)
		}
		recent := s.store.RecentTransfers("acc-1001", 1)
		if len(recent) != 1 || !reflect.DeepEqual(recent[0], got) {
			t.Fatalf("stored %v, returned %v", recent, got)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 10)) != 2 {
		t.Fatal("unexpected transfer count")
	}
}
