package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, dest := range []string{"acc-1003", "acc-1008"} {
		rec := httptest.NewRecorder()
		body := `{"from_account":"acc-1001","to_account":"` + dest + `","amount":10000,"currency":"EUR","memo":"rent"}`
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(tr.ID); err != nil || id == uuid.Nil() || tr.ID == previous {
			t.Fatalf("invalid or duplicate ID %q", tr.ID)
		}
		previous = tr.ID
		recent := s.store.RecentTransfers(dest, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.Memo != "rent" || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if dest == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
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
		{"acc-1001", 400}, {"missing", 404}, {"acc-1005", 409}, {"acc-1006", 409}, {"acc-1002", 400}, {"acc-1008", 409},
	} {
		rec := httptest.NewRecorder()
		body := `{"from_account":"acc-1001","to_account":"` + tc.dest + `","amount":999999,"currency":"EUR"}`
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.dest, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
