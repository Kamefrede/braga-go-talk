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
	seen := map[string]bool{}
	for _, tc := range []struct {
		from, to, currency string
		external           bool
	}{
		{"acc-1001", "acc-1003", "EUR", false},
		{"acc-1007", "acc-1004", "USD", true},
	} {
		body := `{"from_account":"` + tc.from + `","to_account":"` + tc.to + `","currency":"` + tc.currency + `","amount":10000,"memo":"rent"}`
		rec := postTransfer(s, body)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id.String() != got.ID || seen[got.ID] {
			t.Fatalf("invalid or duplicate ID %q", got.ID)
		}
		seen[got.ID] = true
		want := domain.Transfer{ID: got.ID, FromAccount: tc.from, ToAccount: tc.to, Amount: domain.Money{Amount: 10000, Currency: domain.Currency(tc.currency)}, Memo: "rent", CreatedAt: got.CreatedAt}
		if tc.external {
			want.Fee = new(domain.StandardFee(want.Amount))
			want.SettlesOn = new(domain.NextBusinessDay(want.CreatedAt))
		}
		expected, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if got.CreatedAt.IsZero() || strings.TrimSpace(rec.Body.String()) != string(expected) {
			t.Errorf("unexpected transfer %s", rec.Body)
		}
		recent := s.store.RecentTransfers(tc.from, 1)
		if len(recent) != 1 || recent[0].ID != got.ID {
			t.Errorf("recorded transfers: %+v", recent)
		}
	}
}

func TestRejectedTransfers(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"from_account":"acc-1001","to_account":"missing","amount":1,"currency":"EUR"}`, 404},
		{`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, 400},
		{`{"from_account":"acc-1001","to_account":"acc-1003","amount":999999,"currency":"EUR"}`, 409},
		{`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`, 409},
	} {
		if rec := postTransfer(s, tc.body); rec.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.body, rec.Code, tc.status)
		}
	}
	if len(s.store.RecentTransfers("acc-1001", 1)) != 0 {
		t.Error("recorded rejected transfer")
	}
}
