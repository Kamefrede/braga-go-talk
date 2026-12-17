package api

import (
	"encoding/json"
	"net/http/httptest"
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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for _, to := range []string{"acc-1003", "acc-1008", "acc-1008"} {
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+to+`","amount":10000,"currency":"eur","memo":"rent"}`)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(tr.ID); err != nil || id == uuid.Nil() || seen[tr.ID] {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		seen[tr.ID] = true
		if tr.CreatedAt.IsZero() || tr.Memo != "rent" || tr.ToAccount != to || tr.FromAccount != "acc-1001" || tr.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
		recent := s.store.RecentTransfers(to, 1)
		if len(recent) != 1 {
			t.Fatal("missing transfer")
		}
		stored, err := json.Marshal(recent[0])
		if err != nil || string(stored) != strings.TrimSpace(rec.Body.String()) {
			t.Fatalf("stored %s, returned %s", stored, rec.Body)
		}
	}
}

func TestTransferRejections(t *testing.T) {
	s := newTestServer(t)
	const valid = `{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"{", 400}, {valid + valid, 400},
		{strings.Replace(valid, "EUR", "XYZ", 1), 400},
		{strings.Replace(valid, "100,", "0,", 1), 400},
		{strings.Replace(valid, "100,", "999999,", 1), 409},
		{strings.Replace(valid, "1003", "1001", 1), 400},
		{strings.Replace(valid, "1003", "1002", 1), 400},
		{strings.Replace(valid, "1003", "9999", 1), 404},
		{strings.Replace(valid, "1003", "1005", 1), 409},
		{strings.Replace(valid, "1003", "1006", 1), 409},
	} {
		if rec := postTransfer(s, tc.body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("recorded rejected transfer")
	}
}
