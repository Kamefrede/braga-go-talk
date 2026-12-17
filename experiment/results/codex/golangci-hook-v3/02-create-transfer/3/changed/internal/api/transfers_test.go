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

func postTransfer(s *Server, to string, amount int64) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"eur","memo":"rent"}`, to, amount)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		rec := postTransfer(s, to, 10000)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		want := domain.Transfer{ID: got.ID, CreatedAt: got.CreatedAt, FromAccount: "acc-1001", ToAccount: to, Amount: domain.Money{Amount: 10000, Currency: domain.EUR}, Memo: "rent"}
		if to == "acc-1008" {
			want.Fee = new(domain.StandardFee(want.Amount))
			want.SettlesOn = new(domain.NextBusinessDay(want.CreatedAt))
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Errorf("unexpected optional fields: %s", rec.Body)
		}
		if got.CreatedAt.IsZero() || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(s.store.RecentTransfers(to, 1), []domain.Transfer{want}) {
			t.Fatalf("unexpected response or stored transfer: %s", rec.Body)
		}
	}
}

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		to     string
		amount int64
		status int
	}{
		{"missing", 1, 404}, {"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400}, {"acc-1003", 999999, 409}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409},
	} {
		if rec := postTransfer(s, tc.to, tc.amount); rec.Code != tc.status {
			t.Errorf("%+v: got %d: %s", tc, rec.Code, rec.Body)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded a rejected transfer")
	}
}
