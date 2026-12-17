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
		{"GET", "acc-1001", http.StatusOK},
		{"GET", "acc-9999", http.StatusNotFound},
		{"GET", "acc-1006", http.StatusGone},
		{"GET", "acc-1005", http.StatusLocked},
		{"POST", "acc-1001", http.StatusMethodNotAllowed},
		{"HEAD", "acc-1001", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.method+" "+tt.id, func(t *testing.T) {
			rec := serve(t, s, tt.method, "/accounts/"+tt.id)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want == http.StatusMethodNotAllowed {
				if allow := rec.Header().Get("Allow"); allow != "GET" {
					t.Errorf("Allow = %q, want GET", allow)
				}
				return
			}
			var body struct {
				ID, Error string
				Since     string `json:"hibernating_since"`
				Fee       struct {
					Amount   int
					Currency string
				} `json:"wake_up_fee"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tt.want == http.StatusOK && body.ID != tt.id {
				t.Errorf("account ID = %q, want %q", body.ID, tt.id)
			}
			if tt.want != http.StatusOK && body.Error == "" {
				t.Error("missing error message")
			}
			if tt.want == http.StatusLocked && (body.Since != "2025-03-02" || body.Fee.Amount != 500 || body.Fee.Currency != "EUR") {
				t.Errorf("unexpected hibernation details: %s", rec.Body)
			}
		})
	}
}
