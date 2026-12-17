package api

import (
	"encoding/json"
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
	for _, body := range []string{
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":10000,"currency":"eur","memo":"test"}`,
		`{"from_account":"acc-1007","to_account":"acc-1004","amount":10000,"currency":"USD","memo":"test"}`,
	} {
		rec := postTransfer(s, body)
		if rec.Code != 201 {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		recent := s.store.RecentTransfers(tr.FromAccount, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.Amount.Amount != 10000 || tr.Memo != "test" || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if tr.FromAccount == "acc-1001" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	before, _ := s.store.Balance("acc-1001")
	for body, want := range map[string]int{
		`{`: 400,
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`:   400,
		`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`:      400,
		`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`:       404,
		`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`:      409,
		`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`: 409,
	} {
		if rec := postTransfer(s, body); rec.Code != want {
			t.Errorf("%s got %d want %d", body, rec.Code, want)
		}
	}
	if after, _ := s.store.Balance("acc-1001"); after != before || len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer changed store")
	}
}
