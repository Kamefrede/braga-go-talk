package api

import (
	"encoding/json"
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
	var lastID string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"EUR","memo":"rent"}`, to))
		if rec.Code != 201 {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == lastID {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		lastID = got.ID
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || !reflect.DeepEqual(recent[0], got) || got.Memo != "rent" || got.CreatedAt.IsZero() {
			t.Fatalf("response %s, stored %+v", rec.Body, recent)
		}
		if to == "acc-1003" {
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
	before, _ := s.store.Balance("acc-1001")
	for _, tc := range []struct {
		to     string
		amount int
		status int
	}{
		{"missing", 1, 404}, {"acc-1001", 1, 400}, {"acc-1003", 0, 400}, {"acc-1002", 1, 400}, {"acc-1003", 999999, 409}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409},
	} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount))
		if rec.Code != tc.status {
			t.Errorf("%+v: %d %s", tc, rec.Code, rec.Body)
		}
	}
	if rec := postTransfer(s, "{"); rec.Code != 400 {
		t.Errorf("malformed JSON returned %d", rec.Code)
	}
	after, _ := s.store.Balance("acc-1001")
	if before != after || len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer changed store")
	}
}
