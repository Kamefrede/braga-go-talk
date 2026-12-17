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
			t.Fatalf("bad or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		if tr.CreatedAt.IsZero() || tr.Memo != "rent" || tr.ToAccount != to || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if got := s.store.RecentTransfers("acc-1001", 1); !reflect.DeepEqual(got, []domain.Transfer{tr}) {
			t.Fatalf("stored %+v, returned %+v", got, tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Errorf("unexpected fields: %s", rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Errorf("wrong fee or settlement: %s", rec.Body)
		}
	}
}

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	const prefix = `{"from_account":"acc-1001","currency":"EUR","to_account":`
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"{", 400},
		{prefix + `"acc-1003","amount":1} {}`, 400},
		{prefix + `"acc-1001","amount":1}`, 400},
		{prefix + `"acc-1003","amount":0}`, 400},
		{prefix + `"acc-1002","amount":1}`, 400},
		{prefix + `"missing","amount":1}`, 404},
		{prefix + `"acc-1005","amount":1}`, 409},
		{prefix + `"acc-1006","amount":1}`, 409},
		{prefix + `"acc-1003","amount":999999}`, 409},
	} {
		if rec := postTransfer(s, tc.body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
