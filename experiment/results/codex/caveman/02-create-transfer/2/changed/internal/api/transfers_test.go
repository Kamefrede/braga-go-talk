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
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		body := `{"from_account":"acc-1001","to_account":"` + to + `","amount":10000,"currency":"EUR","memo":"rent"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == previous {
			t.Fatalf("invalid or reused UUID %q", got.ID)
		}
		previous = got.ID
		if got.Memo != "rent" || got.CreatedAt.IsZero() || !reflect.DeepEqual(s.store.RecentTransfers(to, 1), []domain.Transfer{got}) {
			t.Fatalf("unexpected transfer %+v", got)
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
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`, 404},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`, 409},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, 400},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(tc.body)))
		if rec.Code != tc.status {
			t.Errorf("%s got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
