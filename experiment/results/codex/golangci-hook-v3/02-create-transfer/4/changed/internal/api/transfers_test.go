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
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id == uuid.Nil() || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || recent[0].ID != got.ID || got.Memo != "rent" || got.CreatedAt.IsZero() || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body.String())
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Fatal(rec.Body.String())
		}
	}
}

func TestCreateTransferErrors(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`, 404},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, 400},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`, 409},
	} {
		if rec := postTransfer(s, tc.body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
