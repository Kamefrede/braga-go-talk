package api

import (
	"encoding/json/v2"
	"net/http"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)
	for _, tt := range []struct {
		method, id string
		want       int
	}{
		{"GET", "acc-1001", http.StatusOK},
		{"GET", "missing", http.StatusNotFound},
		{"GET", "acc-1006", http.StatusGone},
		{"GET", "acc-1005", http.StatusLocked},
		{"POST", "acc-1001", http.StatusMethodNotAllowed},
		{"HEAD", "acc-1001", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.method+"_"+tt.id, func(t *testing.T) {
			rec := serve(t, s, tt.method, "/accounts/"+tt.id)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
			switch tt.want {
			case http.StatusOK:
				var account domain.Account
				if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil || account.ID != tt.id {
					t.Fatalf("account = %s, error = %v", rec.Body, err)
				}
			case http.StatusLocked:
				var body struct {
					Since time.Time    `json:"hibernating_since"`
					Fee   domain.Money `json:"wake_up_fee"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Since.Format(time.DateOnly) != "2025-03-02" || body.Fee.Amount != 500 || body.Fee.Currency != domain.EUR {
					t.Errorf("unexpected response %s", rec.Body)
				}
			}
		})
	}
}
