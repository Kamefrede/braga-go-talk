package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"grumblewick/internal/domain"
)

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	post := func(body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("POST", "/transfers", strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("expected %d, got %d: %s", status, rec.Code, rec.Body)
		}
		return rec
	}
	const prefix = `{"from_account":"acc-1001","amount":10000,"currency":"eur","memo":"rent","to_account":`
	post(prefix+`"acc-1003"} {}`, 400)
	post(prefix+`"acc-1002"}`, 400)
	post(prefix+`"missing"}`, 404)
	post(prefix+`"acc-1005"}`, 409)

	var previous string
	for _, dest := range []string{"acc-1003", "acc-1008"} {
		rec := post(prefix+`"`+dest+`"}`, 201)
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || got.ID == previous {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		previous = got.ID
		saved := s.store.RecentTransfers(dest, 1)
		if len(saved) != 1 || saved[0].ID != got.ID || got.Memo != "rent" || got.CreatedAt.IsZero() || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", got)
		}
		if dest == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
}
