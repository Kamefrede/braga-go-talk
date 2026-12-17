package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func TestGetAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var got domain.Account
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := domain.Account{
		ID:         "acc-1001",
		CustomerID: "cus-001",
		Nickname:   "Rainy day jar",
		Balance:    domain.Money{Amount: 1_250_00, Currency: domain.EUR},
		Status:     domain.StatusActive,
		OpenedAt:   time.Date(2019, time.April, 2, 0, 0, 0, 0, time.UTC),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("account = %+v, want %+v", got, want)
	}
}

func TestGetAccountErrors(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		status  int
		message string
	}{
		{name: "unknown", target: "/accounts/acc-404", status: http.StatusNotFound, message: "account not found"},
		{name: "closed", target: "/accounts/acc-1006", status: http.StatusGone, message: "account closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, newTestServer(t), http.MethodGet, tt.target)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, body = %s; want %d", rec.Code, rec.Body, tt.status)
			}
			var body errorResponse
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Error != tt.message {
				t.Errorf("error = %q, want %q", body.Error, tt.message)
			}
		})
	}
}

func TestGetHibernatingAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	if rec.Code != http.StatusLocked {
		t.Fatalf("status = %d, body = %s; want %d", rec.Code, rec.Body, http.StatusLocked)
	}

	var body struct {
		Error            string       `json:"error"`
		HibernatingSince time.Time    `json:"hibernating_since"`
		WakeUpFee        domain.Money `json:"wake_up_fee"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "account hibernating" {
		t.Errorf("error = %q, want account hibernating", body.Error)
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
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			rec := serve(t, newTestServer(t), method, "/accounts/acc-1001")
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("status = %d, body = %s; want %d", rec.Code, rec.Body, http.StatusMethodNotAllowed)
			}
			if got := rec.Header().Get("Allow"); got != http.MethodGet {
				t.Errorf("Allow = %q, want GET", got)
			}
		})
	}
}
