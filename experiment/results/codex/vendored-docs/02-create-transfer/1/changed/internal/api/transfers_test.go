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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	for _, tc := range []struct {
		to     string
		amount int
		status int
	}{
		{"acc-1003", 10000, 201},
		{"acc-1008", 10000, 201},
		{"missing", 100, 404},
		{"acc-1001", 100, 400},
		{"acc-1002", 100, 400},
		{"acc-1003", 0, 400},
		{"acc-1003", 999999, 409},
		{"acc-1005", 100, 409},
		{"acc-1006", 100, 409},
	} {
		body := fmt.Sprintf(`{"from_account":"acc-1001","to_account":%q,"amount":%d,"currency":"EUR","memo":"test"}`, tc.to, tc.amount)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
		if rec.Code != tc.status {
			t.Fatalf("%s: got %d %s", body, rec.Code, rec.Body)
		}
		history := s.store.RecentTransfers("acc-1001", 100)
		if tc.status != 201 {
			if len(history) != len(seen) {
				t.Fatal("rejected transfer recorded")
			}
			continue
		}
		var got domain.Transfer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, err := uuid.Parse(got.ID); err != nil || seen[got.ID] {
			t.Fatalf("invalid or repeated ID %q", got.ID)
		}
		seen[got.ID] = true
		if len(history) != len(seen) || !reflect.DeepEqual(history[0], got) || got.CreatedAt.IsZero() || got.Memo != "test" || got.ToAccount != tc.to || got.Amount != (domain.Money{Amount: 10000, Currency: domain.EUR}) {
			t.Fatalf("unexpected transfer %+v, history %+v", got, history)
		}
		if tc.to == "acc-1003" {
			if strings.Contains(rec.Body.String(), `"fee"`) || strings.Contains(rec.Body.String(), `"settles_on"`) {
				t.Fatal(rec.Body)
			}
		} else if got.Fee == nil || *got.Fee != domain.StandardFee(got.Amount) || got.SettlesOn == nil || !got.SettlesOn.Equal(domain.NextBusinessDay(got.CreatedAt)) {
			t.Fatal(rec.Body)
		}
	}
}
