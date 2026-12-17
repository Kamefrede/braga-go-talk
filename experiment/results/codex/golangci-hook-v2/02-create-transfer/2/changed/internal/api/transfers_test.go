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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	var previous string
	for _, to := range []string{"acc-1003", "acc-1008"} {
		body := `{"from_account":"acc-1001","to_account":"` + to + `","amount":10000,"currency":"eur","memo":"test"}`
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(tr.ID); err != nil || id == uuid.Nil() || tr.ID == previous {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		previous = tr.ID
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 || recent[0].ID != tr.ID || tr.CreatedAt.IsZero() || tr.Memo != "test" || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v, stored %+v", tr, recent)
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

func TestCreateTransferErrors(t *testing.T) {
	s := newTestServer(t)
	body := `{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"{", 400}, {body + "{}", 400},
		{strings.Replace(body, "acc-1003", "missing", 1), 404},
		{strings.Replace(body, "acc-1003", "acc-1005", 1), 409},
		{strings.Replace(body, "acc-1003", "acc-1006", 1), 409},
		{strings.Replace(body, "acc-1003", "acc-1001", 1), 400},
		{strings.Replace(body, "EUR", "USD", 1), 400},
		{strings.Replace(body, ":100", ":0", 1), 400},
		{strings.Replace(body, ":100", ":999999", 1), 409},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(tc.body)))
		if rec.Code != tc.status {
			t.Errorf("%s got %d want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
