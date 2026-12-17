package api

import (
	"encoding/json/v2"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		body := `{"from_account":"acc-1001","to_account":"` + to + `","amount":10000,"currency":"EUR","memo":"test"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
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

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for body, status := range map[string]int{
		`{`: 400,
		`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`:       404,
		`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`:      409,
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`: 409,
		`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`:      400,
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != status {
			t.Errorf("%s got %d, want %d", body, rec.Code, status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
