package api

import (
	"encoding/json"
	"net/http/httptest"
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
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+to+`","amount":10000,"currency":"EUR","memo":"rent"}`)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or duplicate ID %q", tr.ID)
		}
		previous = tr.ID
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.Memo != "rent" || tr.Amount.Amount != 10000 || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body.String())
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body.String())
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to     string
		status int
	}{
		{"acc-1001", 400}, {"missing", 404}, {"acc-1002", 400}, {"acc-1005", 409}, {"acc-1006", 409}, {"acc-1008", 409},
	} {
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+tc.to+`","amount":999999,"currency":"EUR"}`)
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.to, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`); rec.Code != 400 {
		t.Errorf("trailing JSON: status %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
