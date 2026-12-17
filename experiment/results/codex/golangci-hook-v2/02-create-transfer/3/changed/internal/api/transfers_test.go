package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func postTransfer(s *Server, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
	return rec
}

const transferBody = `{"from_account":"acc-1001","to_account":"%s","amount":%d,"currency":"eur","memo":"gift"}`

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, fmt.Sprintf(transferBody, to, 10000))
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
		want := domain.Transfer{ID: tr.ID, CreatedAt: tr.CreatedAt, FromAccount: "acc-1001", ToAccount: to, Amount: domain.Money{Amount: 10000, Currency: domain.EUR}, Memo: "gift"}
		if to == "acc-1008" {
			want.Fee = new(domain.StandardFee(want.Amount))
			want.SettlesOn = new(domain.NextBusinessDay(want.CreatedAt))
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Fatalf("unexpected optional fields: %s", rec.Body)
		}
		if tr.CreatedAt.IsZero() || !reflect.DeepEqual(tr, want) || !reflect.DeepEqual(s.store.RecentTransfers(to, 1), []domain.Transfer{want}) {
			t.Fatalf("unexpected response or stored transfer: %+v", tr)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"missing", 100, 404}, {"acc-1005", 100, 409}, {"acc-1006", 100, 409}, {"acc-1001", 100, 400}, {"acc-1002", 100, 400}, {"acc-1003", 0, 400}, {"acc-1003", 999999, 409},
	} {
		rec := postTransfer(s, fmt.Sprintf(transferBody, tc.to, tc.amount))
		if rec.Code != tc.status {
			t.Errorf("%+v: got %d", tc, rec.Code)
		}
	}
	if rec := postTransfer(s, fmt.Sprintf(transferBody, "acc-1003", 100)+"{}"); rec.Code != 400 {
		t.Errorf("trailing JSON: got %d", rec.Code)
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
