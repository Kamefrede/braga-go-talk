package api

import (
	"encoding/json"
	"net/http"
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
		body     string
		external bool
	}{
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`, false},
		{`{"from_account":"acc-1007","to_account":"acc-1004","amount":10000,"currency":"USD","memo":"rent"}`, true},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(tc.body)))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || seen[tr.ID] {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		seen[tr.ID] = true
		if stored := s.store.RecentTransfers(tr.FromAccount, 1); len(stored) != 1 || !reflect.DeepEqual(stored[0], tr) {
			t.Fatalf("stored %v, returned %v", stored, tr)
		}
		if tc.external {
			if tr.Memo != "rent" || tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
				t.Errorf("unexpected transfer %+v", tr)
			}
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Errorf("unexpected fields: %s", rec.Body)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for body, want := range map[string]int{
		`{`: 400,
		`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`:       404,
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`: 409,
		`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`:      400,
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		if rec.Code != want {
			t.Errorf("%s: got %d, want %d", body, rec.Code, want)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
