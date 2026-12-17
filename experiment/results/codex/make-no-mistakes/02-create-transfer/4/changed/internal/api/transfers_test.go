package api

import (
	"encoding/json"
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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for _, tc := range []struct {
		from, to, currency string
		external           bool
	}{
		{"acc-1001", "acc-1003", "EUR", false},
		{"acc-1004", "acc-1007", "USD", true},
	} {
		body, err := json.Marshal(transferRequest{FromAccount: tc.from, ToAccount: tc.to, Amount: 10000, Currency: tc.currency, Memo: "test"})
		if err != nil {
			t.Fatal(err)
		}
		rec := postTransfer(s, string(body))
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var tr domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		id, err := uuid.Parse(tr.ID)
		if err != nil || id == uuid.Nil() || seen[tr.ID] {
			t.Fatalf("invalid or repeated ID %q", tr.ID)
		}
		seen[tr.ID] = true
		if tr.CreatedAt.IsZero() || tr.Memo != "test" || tr.Amount.Amount != 10000 || tr.FromAccount != tc.from || tr.ToAccount != tc.to || string(tr.Amount.Currency) != tc.currency {
			t.Fatalf("unexpected transfer %+v", tr)
		}
		if !reflect.DeepEqual(s.store.RecentTransfers(tc.from, 1), []domain.Transfer{tr}) {
			t.Fatal("stored transfer differs from response")
		}
		if tc.external {
			if tr.Fee == nil || *tr.Fee != domain.StandardFee(tr.Amount) || tr.SettlesOn == nil || !tr.SettlesOn.Equal(domain.NextBusinessDay(tr.CreatedAt)) {
				t.Fatalf("wrong fee or settlement %+v", tr)
			}
		} else if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
			t.Fatal(rec.Body)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	before, _ := s.store.Balance("acc-1001")
	for _, tc := range []struct {
		to     string
		amount int64
		status int
	}{
		{"missing", 1, 404}, {"acc-1005", 1, 409}, {"acc-1006", 1, 409}, {"acc-1003", 999999, 409},
		{"acc-1001", 1, 400}, {"acc-1002", 1, 400}, {"acc-1003", 0, 400},
	} {
		body, err := json.Marshal(transferRequest{FromAccount: "acc-1001", ToAccount: tc.to, Amount: tc.amount, Currency: "EUR"})
		if err != nil {
			t.Fatal(err)
		}
		if rec := postTransfer(s, string(body)); rec.Code != tc.status {
			t.Errorf("%s got %d want %d", body, rec.Code, tc.status)
		}
	}
	if rec := postTransfer(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"EUR"} {}`); rec.Code != 400 {
		t.Errorf("trailing JSON got %d", rec.Code)
	}
	after, _ := s.store.Balance("acc-1001")
	if before != after || len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Fatal("rejected transfer affected store")
	}
}
