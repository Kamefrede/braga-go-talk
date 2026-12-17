package api

import (
	"encoding/json/v2"
	"fmt"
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
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"EUR","memo":"rent"}`, to)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		want := domain.Transfer{ID: got.ID, FromAccount: "acc-1001", ToAccount: to, Amount: domain.Money{Amount: 10000, Currency: domain.EUR}, Memo: "rent", CreatedAt: got.CreatedAt}
		if to == "acc-1008" {
			want.Fee = new(domain.StandardFee(want.Amount))
			want.SettlesOn = new(domain.NextBusinessDay(want.CreatedAt))
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Errorf("unexpected settlement fields: %s", rec.Body)
		}
		if got.CreatedAt.IsZero() || !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if recent := s.store.RecentTransfers(to, 1); !reflect.DeepEqual(recent, []domain.Transfer{want}) {
			t.Fatalf("stored transfers %+v", recent)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400}, {"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1003", 999999, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
