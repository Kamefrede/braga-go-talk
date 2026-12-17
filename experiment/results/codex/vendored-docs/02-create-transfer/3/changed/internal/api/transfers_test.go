package api

import (
	"encoding/json"
	"fmt"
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
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"EUR","memo":"rent"}`, to)
		rec := postTransfer(s, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(tr.ID); err != nil || id == uuid.Nil() || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		if tr.CreatedAt.IsZero() || tr.Memo != "rent" || tr.ToAccount != to || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatalf("unexpected optional fields: %s", rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatalf("wrong fee or settlement: %s", rec.Body)
		}
		if got := s.store.RecentTransfers("acc-1001", 1); !reflect.DeepEqual(got, []domain.Transfer{tr}) {
			t.Fatalf("recorded transfers: %+v", got)
		}
	}
}

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to     string
		amount int
		status int
	}{
		{"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400}, {"acc-1003", 999999, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount)
		if rec := postTransfer(s, body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", body, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, "{"); rec.Code != 400 {
		t.Errorf("malformed JSON returned %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
