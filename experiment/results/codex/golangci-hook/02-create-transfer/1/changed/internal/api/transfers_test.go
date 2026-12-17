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
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":10000,"currency":"eur","memo":"trip"}`, to))
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id == uuid.Nil() || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		if got.CreatedAt.IsZero() || got.Memo != "trip" || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("transfer = %+v", got)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Errorf("unexpected settlement fields: %s", rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Errorf("incorrect settlement: %s", rec.Body)
		}
		if recent := s.store.RecentTransfers(to, 1); len(recent) != 1 || !reflect.DeepEqual(recent[0], got) {
			t.Fatalf("recorded transfers = %+v", recent)
		}
	}
}

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	if rec := postTransfer(s, "{"); rec.Code != 400 {
		t.Errorf("malformed JSON returned %d", rec.Code)
	}
	for _, tt := range []struct {
		to             string
		amount, status int
	}{
		{"acc-1001", 1, 400}, {"acc-1003", 0, 400}, {"acc-1002", 1, 400}, {"missing", 1, 404},
		{"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1003", 200000, 409},
	} {
		rec := postTransfer(s, fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR"}`, tt.to, tt.amount))
		if rec.Code != tt.status {
			t.Errorf("%+v: status %d", tt, rec.Code)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
