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
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id == uuid.Nil() || got.ID == previous {
			t.Fatalf("invalid or reused ID %q", got.ID)
		}
		previous = got.ID
		if got.CreatedAt.IsZero() || got.Memo != "rent" || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Errorf("unexpected fields: %s", rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Errorf("incorrect fee or settlement: %s", rec.Body)
		}
		if recent := s.store.RecentTransfers(to, 1); !reflect.DeepEqual(recent, []domain.Transfer{got}) {
			t.Errorf("recorded transfers = %+v, response = %+v", recent, got)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	const prefix = `{"from_account":"acc-1001","currency":"EUR","to_account":`
	for _, tt := range []struct {
		suffix string
		status int
	}{
		{`"acc-1003","amount":10} {}`, 400},
		{`"acc-1001","amount":10}`, 400},
		{`"acc-1002","amount":10}`, 400},
		{`"acc-1003","amount":0}`, 400},
		{`"missing","amount":10}`, 404},
		{`"acc-1005","amount":10}`, 409},
		{`"acc-1006","amount":10}`, 409},
		{`"acc-1003","amount":125001}`, 409},
	} {
		if rec := postTransfer(s, prefix+tt.suffix); rec.Code != tt.status {
			t.Errorf("%s: got %d, want %d", tt.suffix, rec.Code, tt.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
