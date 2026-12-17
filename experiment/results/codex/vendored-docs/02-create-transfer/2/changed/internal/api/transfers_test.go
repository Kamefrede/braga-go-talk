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
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"EUR","memo":"test"}`, to))
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or duplicate ID %q", tr.ID)
		}
		previous = tr.ID
		want := domain.Transfer{ID: tr.ID, CreatedAt: tr.CreatedAt, FromAccount: "acc-1001", ToAccount: to, Amount: domain.Money{Amount: 10000, Currency: domain.EUR}, Memo: "test"}
		if to == "acc-1008" {
			want.Fee = new(domain.StandardFee(want.Amount))
			want.SettlesOn = new(domain.NextBusinessDay(want.CreatedAt))
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Errorf("unexpected optional fields: %s", rec.Body)
		}
		if tr.CreatedAt.IsZero() || !reflect.DeepEqual(tr, want) || !reflect.DeepEqual(s.store.RecentTransfers(to, 1), []domain.Transfer{want}) {
			t.Errorf("unexpected transfer %s", rec.Body)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to             string
		amount, status int
	}{
		{"acc-1001", 1, 400}, {"acc-1003", 0, 400}, {"acc-1002", 1, 400}, {"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1003", 999999, 409},
	} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tc.to, tc.amount))
		if rec.Code != tc.status {
			t.Errorf("%+v got %d %s", tc, rec.Code, rec.Body)
		}
	}
	if postTransfer(s, "{").Code != 400 {
		t.Error("expected 400 for malformed JSON")
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Error("recorded rejected transfer")
	}
}
