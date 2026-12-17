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

func postTransfer(s *Server, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, dest := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+dest+`","amount":10000,"currency":"EUR","memo":"rent"}`)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id == uuid.Nil() || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		if got.Memo != "rent" || got.CreatedAt.IsZero() || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", got)
		}
		recent := s.store.RecentTransfers(dest, 1)
		if len(recent) != 1 || !reflect.DeepEqual(recent[0], got) {
			t.Fatalf("stored %+v, returned %+v", recent, got)
		}
		if dest == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		dest   string
		status int
	}{
		{"acc-1001", 400}, {"acc-1002", 400}, {"missing", 404}, {"acc-1005", 409}, {"acc-1006", 409}, {"acc-1008", 409},
	} {
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+tc.dest+`","amount":125001,"currency":"EUR"}`)
		if rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.dest, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, `{`); rec.Code != 400 {
		t.Errorf("malformed JSON returned %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
