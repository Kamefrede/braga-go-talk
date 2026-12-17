package api

import (
	"encoding/json/v2"
	"grumblewick/internal/domain"
	"testing"
)

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		method, id string
		want       int
	}{
		{"GET", "acc-1001", 200}, {"GET", "acc-9999", 404}, {"GET", "acc-1006", 410}, {"GET", "acc-1005", 423}, {"HEAD", "acc-1001", 405}, {"POST", "acc-1001", 405},
	} {
		t.Run(tc.method+"/"+tc.id, func(t *testing.T) {
			rec := serve(t, s, tc.method, "/accounts/"+tc.id)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.want, rec.Body)
			}
			switch tc.want {
			case 405:
				if allow := rec.Header().Get("Allow"); allow != "GET" {
					t.Errorf("Allow = %q, want GET", allow)
				}
			case 200:
				var a domain.Account
				if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || a.ID != tc.id {
					t.Fatalf("account = %+v, error = %v", a, err)
				}
			case 423:
				var body struct {
					Since string       `json:"hibernating_since"`
					Fee   domain.Money `json:"wake_up_fee"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Since != "2025-03-02T00:00:00Z" || body.Fee.Amount != 500 || body.Fee.Currency != domain.EUR {
					t.Errorf("body = %s", rec.Body)
				}
			}
		})
	}
}
