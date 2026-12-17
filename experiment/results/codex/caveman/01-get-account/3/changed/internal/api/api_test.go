package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"grumblewick/internal/domain"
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
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"acc-1001", http.StatusOK},
		{"acc-9999", http.StatusNotFound},
		{"acc-1006", http.StatusGone},
		{"acc-1005", http.StatusLocked},
	} {
		t.Run(tc.id, func(t *testing.T) {
			rec := serve(t, s, http.MethodGet, "/accounts/"+tc.id)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			var body struct {
				ID    string       `json:"id"`
				Since string       `json:"hibernating_since"`
				Fee   domain.Money `json:"wake_up_fee"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.status == http.StatusOK && body.ID != tc.id {
				t.Errorf("id = %q, want %q", body.ID, tc.id)
			}
			if tc.status == http.StatusLocked && (body.Since != "2025-03-02T00:00:00Z" || body.Fee != (domain.Money{Amount: 500, Currency: domain.EUR})) {
				t.Errorf("unexpected hibernation details: %+v", body)
			}
		})
	}
}

func TestGetAccountRejectsOtherMethods(t *testing.T) {
	s := newTestServer(t)
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		rec := serve(t, s, method, "/accounts/acc-1001")
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
			t.Errorf("%s: status = %d, Allow = %q", method, rec.Code, rec.Header().Get("Allow"))
		}
	}
}
