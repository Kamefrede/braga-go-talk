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
	if account.ID != "acc-1001" || account.CustomerID != "cus-001" || account.Nickname != "Rainy day jar" {
		t.Errorf("account = %+v", account)
	}
}

func TestGetAccountNotFoundAndClosed(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		name    string
		target  string
		want    int
		message string
	}{
		{name: "not found", target: "/accounts/acc-404", want: http.StatusNotFound, message: "account not found"},
		{name: "closed", target: "/accounts/acc-1006", want: http.StatusGone, message: "account closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, s, http.MethodGet, tt.target)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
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

func TestGetAccountHibernating(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	if rec.Code != http.StatusLocked {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusLocked, rec.Body)
	}

	var body accountHibernation
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	wantSince := time.Date(2025, time.March, 2, 0, 0, 0, 0, time.UTC)
	if !body.HibernatingSince.Equal(wantSince) {
		t.Errorf("hibernating since = %s, want %s", body.HibernatingSince, wantSince)
	}
	wantFee := domain.Money{Amount: 500, Currency: domain.EUR}
	if body.WakeUpFee != wantFee {
		t.Errorf("wake-up fee = %+v, want %+v", body.WakeUpFee, wantFee)
	}
	if body.Error == "" {
		t.Error("error message is empty")
	}
}

func TestGetAccountRejectsOtherMethods(t *testing.T) {
	s := newTestServer(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := serve(t, s, method, "/accounts/acc-1001")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d, want %d", method, rec.Code, http.StatusMethodNotAllowed)
		}
		if allow := rec.Header().Get("Allow"); allow == "" {
			t.Errorf("%s response has no Allow header", method)
		}
	}
}
