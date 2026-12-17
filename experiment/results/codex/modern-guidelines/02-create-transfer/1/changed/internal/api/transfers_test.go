package api

import (
	"encoding/json/v2"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func postTransfer(s *Server, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"eur","memo":"rent"}`, to))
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
		if tr.CreatedAt.IsZero() || tr.Amount.Amount != 10000 || tr.Amount.Currency != domain.EUR || tr.Memo != "rent" {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
		if saved := s.store.RecentTransfers(to, 1); len(saved) != 1 || !reflect.DeepEqual(saved[0], tr) {
			t.Fatalf("stored %+v, returned %+v", saved, tr)
		}
	}
}

func TestRejectTransfer(t *testing.T) {
	s := newTestServer(t)
	before, _ := s.store.Balance("acc-1001")
	for _, tc := range []struct {
		to     string
		amount int
		status int
	}{
		{"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1003", 999999, 409}, {"acc-1003", 0, 400}, {"acc-1001", 1, 400}, {"acc-1002", 1, 400},
	} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount))
		if rec.Code != tc.status {
			t.Errorf("%+v: got %d", tc, rec.Code)
		}
	}
	if rec := postTransfer(s, "{"); rec.Code != 400 {
		t.Errorf("malformed JSON returned %d", rec.Code)
	}
	if after, _ := s.store.Balance("acc-1001"); after != before || len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer changed store")
	}
}
