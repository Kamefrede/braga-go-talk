package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"grumblewick/internal/domain"
)

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)
	rec := serve(t, s, http.MethodGet, "/accounts/acc-1001")
	var account domain.Account
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &account) != nil || account.ID != "acc-1001" {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	for path, want := range map[string]int{"/accounts/missing": http.StatusNotFound, "/accounts/acc-1006": http.StatusGone} {
		if rec := serve(t, s, http.MethodGet, path); rec.Code != want {
			t.Errorf("GET %s status = %d, want %d", path, rec.Code, want)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		rec := serve(t, s, method, "/accounts/acc-1001")
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
			t.Errorf("%s status = %d, Allow = %q", method, rec.Code, rec.Header().Get("Allow"))
		}
	}
}

func TestGetHibernatingAccount(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/accounts/acc-1005")
	var body struct {
		Since string       `json:"hibernating_since"`
		Fee   domain.Money `json:"wake_up_fee"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusLocked || body.Since != "2025-03-02T00:00:00Z" || body.Fee != (domain.Money{Amount: 500, Currency: domain.EUR}) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}
