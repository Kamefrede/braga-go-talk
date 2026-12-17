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
		rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"`+to+`","amount":10000,"currency":"EUR","memo":"test"}`)
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(tr.ID); err != nil || seen[tr.ID] {
			t.Fatalf("invalid or duplicate ID %q", tr.ID)
		}
		seen[tr.ID] = true
		stored := s.store.RecentTransfers(to, 1)
		if len(stored) != 1 || stored[0].ID != tr.ID || tr.Memo != "test" || tr.CreatedAt.IsZero() {
			t.Fatalf("unexpected transfer %+v, stored %+v", tr, stored)
		}
		if to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
	balance, err := s.store.Balance("acc-1001")
	if err != nil || balance.Amount != 95000 {
		t.Fatalf("balance %v, error %v", balance, err)
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	body := `{"from_account":"acc-1001","to_account":"acc-1003","amount":100,"currency":"EUR"}`
	for input, want := range map[string]int{
		body + "{}": 400,
		strings.Replace(body, "acc-1003", "missing", 1):  404,
		strings.Replace(body, "acc-1003", "acc-1005", 1): 409,
		strings.Replace(body, "acc-1003", "acc-1006", 1): 409,
		strings.Replace(body, "acc-1003", "acc-1001", 1): 400,
		strings.Replace(body, "EUR", "GBP", 1):           400,
		strings.Replace(body, ":100", ":0", 1):           400,
		strings.Replace(body, ":100", ":999999", 1):      409,
	} {
		if rec := postTransfer(s, input); rec.Code != want {
			t.Errorf("%s got %d want %d", input, rec.Code, want)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer recorded")
	}
}
