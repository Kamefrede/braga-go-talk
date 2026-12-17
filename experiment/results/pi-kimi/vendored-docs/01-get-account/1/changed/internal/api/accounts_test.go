package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func TestGetAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var account domain.Account
	if err := json.NewDecoder(rec.Body).Decode(&account); err != nil {
		t.Fatal(err)
	}
	if account.ID != "acc-1001" || account.CustomerID != "cus-001" || account.Status != domain.StatusActive {
		t.Errorf("account = %+v", account)
	}
}

func TestGetAccountErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		name   string
		target string
		want   int
	}{
		{"unknown account", "/accounts/acc-404", http.StatusNotFound},
		{"closed account", "/accounts/acc-1006", http.StatusGone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, s, http.MethodGet, tt.target)
			if rec.Code != tt.want {
				t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
			}
		})
	}
}

func TestGetHibernatingAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	if rec.Code != http.StatusLocked {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var body accountHibernatingResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	wantSince := time.Date(2025, time.March, 2, 0, 0, 0, 0, time.UTC)
	if !body.HibernatingSince.Equal(wantSince) {
		t.Errorf("hibernating_since = %s, want %s", body.HibernatingSince, wantSince)
	}
	wantFee := domain.Money{Amount: 500, Currency: domain.EUR}
	if body.WakeUpFee != wantFee {
		t.Errorf("wake_up_fee = %+v, want %+v", body.WakeUpFee, wantFee)
	}
}

func TestGetAccountRejectsOtherMethods(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodPost, "/accounts/acc-1001")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
		t.Errorf("Allow = %q, want %q", allow, "GET, HEAD")
	}
}
