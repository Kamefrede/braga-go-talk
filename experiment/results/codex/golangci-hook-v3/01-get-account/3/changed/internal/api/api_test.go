package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	st := store.Seeded()
	logger := slog.New(slog.DiscardHandler)
	return NewServer(st, ledger.NewClient(st, 0, logger), logger)
}

func serve(t *testing.T, s *Server, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	rec := serve(t, newTestServer(t), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestListAccounts(t *testing.T) {
	s := newTestServer(t)

	for range 3 {
		rec := serve(t, s, http.MethodGet, "/accounts?customer_id=cus-002")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var body accountList
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Accounts) != 2 || body.Accounts[0].ID != "acc-1004" || body.Accounts[1].ID != "acc-1005" {
			t.Errorf("accounts = %+v", body.Accounts)
		}
	}
}

func TestListAccountsErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		target string
		want   int
	}{
		{"/accounts", http.StatusBadRequest},
		{"/accounts?customer_id=cus-404", http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
		}
	}
}

func TestPanicsBecome500(t *testing.T) {
	s := newTestServer(t)
	s.mux.HandleFunc("/boom", func(http.ResponseWriter, *http.Request) { panic("goose escaped") })
	if rec := serve(t, s, http.MethodGet, "/boom"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

func TestGetAccount(t *testing.T) {
	s := newTestServer(t)
	for _, tt := range []struct {
		method, id string
		want       int
	}{
		{http.MethodGet, "acc-1001", http.StatusOK},
		{http.MethodGet, "acc-9999", http.StatusNotFound},
		{http.MethodGet, "acc-1006", http.StatusGone},
		{http.MethodGet, "acc-1005", http.StatusLocked},
		{http.MethodPost, "acc-1001", http.StatusMethodNotAllowed},
		{http.MethodHead, "acc-1001", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.method+"_"+tt.id, func(t *testing.T) {
			rec := serve(t, s, tt.method, "/accounts/"+tt.id)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
			if rec.Code == http.StatusMethodNotAllowed {
				if got := rec.Header().Get("Allow"); got != http.MethodGet {
					t.Errorf("Allow = %q, want GET", got)
				}
				return
			}
			var body struct {
				ID    string `json:"id"`
				Error string `json:"error"`
				Since string `json:"hibernating_since"`
				Fee   struct {
					Amount   int
					Currency string
				} `json:"wake_up_fee"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code == http.StatusOK && body.ID != tt.id {
				t.Errorf("id = %q, want %q", body.ID, tt.id)
			}
			if rec.Code != http.StatusOK && body.Error == "" {
				t.Error("missing error message")
			}
			if rec.Code == http.StatusLocked && (body.Since != "2025-03-02" || body.Fee.Amount != 500 || body.Fee.Currency != "EUR") {
				t.Errorf("unexpected hibernation details: %s", rec.Body)
			}
		})
	}
}
