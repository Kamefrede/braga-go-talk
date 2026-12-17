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

func postTransfer(s *Server, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+to+`","amount":10000,"currency":"eur","memo":"rent"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		if tr.Memo != "rent" || tr.CreatedAt.IsZero() || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatalf("unexpected optional fields %s", rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatalf("unexpected terms %+v", tr)
		}
		if got := s.store.RecentTransfers(to, 1); !reflect.DeepEqual(got, []domain.Transfer{tr}) {
			t.Fatalf("stored transfers %+v", got)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	const valid = `{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`
	for _, tc := range []struct {
		body   string
		status int
	}{
		{valid + "{}", 400},
		{strings.ReplaceAll(valid, "1003", "1001"), 400},
		{strings.ReplaceAll(valid, "1003", "1002"), 400},
		{strings.ReplaceAll(valid, "1003", "0000"), 404},
		{strings.ReplaceAll(valid, "1003", "1005"), 409},
		{strings.ReplaceAll(valid, "1003", "1006"), 409},
		{strings.ReplaceAll(valid, ":100", ":0"), 400},
		{strings.ReplaceAll(valid, ":100", ":999999"), 409},
	} {
		if rec := postTransfer(s, tc.body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
