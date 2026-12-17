package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"grumblewick/internal/domain"
)

func postTransfer(s *Server, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"eur","memo":"rent"}`, to))
		if rec.Code != 201 {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		id, err := uuid.Parse(tr.ID)
		if err != nil || id.Version() != 4 || id.Variant() != uuid.RFC4122 || seen[tr.ID] {
			t.Fatalf("invalid or duplicate ID %q", tr.ID)
		}
		seen[tr.ID] = true
		if tr.ToAccount != to || tr.Memo != "rent" || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if got := s.store.RecentTransfers("acc-1001", 1); len(got) != 1 || !reflect.DeepEqual(got[0], tr) {
			t.Fatalf("recorded transfers %+v", got)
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

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"acc-1001", 100, 400}, {"acc-1002", 100, 400}, {"acc-1003", 0, 400}, {"missing", 100, 404}, {"acc-1005", 100, 409}, {"acc-1006", 100, 409}, {"acc-1003", 999999, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount)
		if rec := postTransfer(s, body); rec.Code != tc.status {
			t.Errorf("%s got %d, want %d", body, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`); rec.Code != 400 {
		t.Errorf("trailing JSON got %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
