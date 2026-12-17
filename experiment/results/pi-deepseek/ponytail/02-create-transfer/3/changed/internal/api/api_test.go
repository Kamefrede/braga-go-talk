package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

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

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)
	uuidV4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	same := `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"EUR"}`
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(same)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("same-customer status = %d, body = %s", rec.Code, rec.Body)
	}
	var free struct {
		ID        string        `json:"id"`
		Fee       *domain.Money `json:"fee"`
		SettlesOn *time.Time    `json:"settles_on"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&free); err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(free.ID) {
		t.Errorf("id = %q, want UUID v4", free.ID)
	}
	if free.Fee != nil || free.SettlesOn != nil {
		t.Errorf("same-customer fee = %v, settles_on = %v", free.Fee, free.SettlesOn)
	}

	cross := `{"from_account":"acc-1001","to_account":"acc-1008","amount":10000,"currency":"EUR"}`
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(cross)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("cross-customer status = %d, body = %s", rec.Code, rec.Body)
	}
	var charged struct {
		Fee       *domain.Money `json:"fee"`
		SettlesOn *time.Time    `json:"settles_on"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&charged); err != nil {
		t.Fatal(err)
	}
	if charged.Fee == nil || charged.Fee.Amount != 50 || charged.Fee.Currency != domain.EUR {
		t.Errorf("cross-customer fee = %v", charged.Fee)
	}
	if charged.SettlesOn == nil {
		t.Error("cross-customer settles_on is nil")
	}

	bad := `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"DOGE"}`
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(bad)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad currency status = %d, want 400", rec.Code)
	}
}
