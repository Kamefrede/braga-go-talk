package api

import (
	"encoding/json/v2"
	"grumblewick/internal/domain"
	"net/http"
	"testing"
)

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		method, id string
		status     int
	}{
		{"GET", "acc-1001", http.StatusOK},
		{"GET", "acc-9999", http.StatusNotFound},
		{"GET", "acc-1006", http.StatusGone},
		{"GET", "acc-1005", http.StatusLocked},
		{"POST", "acc-1001", http.StatusMethodNotAllowed},
		{"HEAD", "acc-1001", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method+"/"+tc.id, func(t *testing.T) {
			rec := serve(t, s, tc.method, "/accounts/"+tc.id)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.status, rec.Body)
			}
			switch tc.status {
			case http.StatusOK:
				var a domain.Account
				if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || a.ID != tc.id {
					t.Fatalf("account = %s, error = %v", rec.Body, err)
				}
			case http.StatusLocked:
				var body struct {
					Since string       `json:"hibernating_since"`
					Fee   domain.Money `json:"wake_up_fee"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Since != "2025-03-02T00:00:00Z" || body.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
					t.Errorf("unexpected response %s", rec.Body)
				}
			}
		})
	}
}
