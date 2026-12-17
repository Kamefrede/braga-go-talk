package api

import (
	"encoding/json"
	"fmt"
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
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"EUR","memo":"rent"}`, to))
		if rec.Code != 201 {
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
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.Memo != "rent" || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Errorf("unexpected settlement fields: %s", rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != (domain.Money{Amount: 50, Currency: domain.EUR}) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Errorf("incorrect settlement: %s", rec.Body)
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
		{"missing", 1, 404}, {"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400}, {"acc-1003", 999999, 409}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount)
		if rec := postTransfer(s, body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", body, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`); rec.Code != 400 {
		t.Errorf("trailing JSON: got %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Error("recorded rejected transfer")
	}
}
