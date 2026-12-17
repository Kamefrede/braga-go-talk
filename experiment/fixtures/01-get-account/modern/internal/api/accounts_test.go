package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)

	rec := serve(t, s, http.MethodGet, "/accounts/acc-1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var account struct {
		ID       string `json:"id"`
		Nickname string `json:"nickname"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&account); err != nil {
		t.Fatal(err)
	}
	if account.ID != "acc-1001" || account.Nickname != "Rainy day jar" {
		t.Errorf("account = %+v", account)
	}
}

func TestGetAccountErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		method string
		target string
		want   int
	}{
		{http.MethodGet, "/accounts/acc-9999", http.StatusNotFound},
		{http.MethodGet, "/accounts/acc-1006", http.StatusGone},
		{http.MethodGet, "/accounts/acc-1005", http.StatusLocked},
		{http.MethodPost, "/accounts/acc-1001", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		if rec := serve(t, s, tt.method, tt.target); rec.Code != tt.want {
			t.Errorf("%s %s status = %d, want %d", tt.method, tt.target, rec.Code, tt.want)
		}
	}
}

func TestGetHibernatingAccountBody(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	var body struct {
		HibernatingSince string `json:"hibernating_since"`
		WakeUpFee        struct {
			Amount int64 `json:"amount"`
		} `json:"wake_up_fee"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.HibernatingSince != "2025-03-02T00:00:00Z" || body.WakeUpFee.Amount != 500 {
		t.Errorf("body = %+v", body)
	}
}
