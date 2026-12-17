package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestHandleCreateTransferLocal(t *testing.T) {
	post := func(s *Server, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body))
		s.ServeHTTP(rec, req)
		return rec
	}

	s := newTestServer(t)
	rec := post(s, `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"eur"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var same struct {
		ID        string        `json:"id"`
		Amount    domain.Money  `json:"amount"`
		Fee       *domain.Money `json:"fee"`
		SettlesOn *string       `json:"settles_on"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&same); err != nil {
		t.Fatal(err)
	}
	if len(same.ID) != 36 || same.ID[14] != '4' || !strings.Contains("-4", same.ID[13:15]) || same.Fee != nil || same.SettlesOn != nil {
		t.Errorf("same-customer transfer = %+v", same)
	}

	rec = post(s, `{"from_account":"acc-1001","to_account":"acc-1008","amount":5000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var cross struct {
		ID        string        `json:"id"`
		Fee       *domain.Money `json:"fee"`
		SettlesOn *string       `json:"settles_on"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&cross); err != nil {
		t.Fatal(err)
	}
	if cross.ID == same.ID || cross.Fee == nil || cross.Fee.Amount != 25 || cross.SettlesOn == nil {
		t.Errorf("cross-customer transfer = %+v", cross)
	}

	for body, want := range map[string]int{
		`{`: http.StatusBadRequest,
		`{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`:      http.StatusBadRequest,
		`{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`:      http.StatusNotFound,
		`{"from_account":"acc-1003","to_account":"acc-1001","amount":100000,"currency":"EUR"}`: http.StatusConflict,
		`{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"CHF"}`:      http.StatusConflict,
		`{"from_account":"acc-1001","to_account":"acc-1005","amount":1,"currency":"EUR"}`:      http.StatusConflict,
		`{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`:      http.StatusBadRequest,
	} {
		if rec := post(s, body); rec.Code != want {
			t.Errorf("POST %s status = %d, want %d (body %s)", body, rec.Code, want, rec.Body)
		}
	}
}
