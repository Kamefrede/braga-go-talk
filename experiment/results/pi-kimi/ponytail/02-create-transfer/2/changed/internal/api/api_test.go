package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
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

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransferWithinCustomer(t *testing.T) {
	s := newTestServer(t)
	body := `{"from_account":"acc-1001","to_account":"acc-1003","amount":5000,"currency":"EUR","memo":"biscuits"}`
	rec := postTransfer(t, s, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(transfer.ID) {
		t.Errorf("ID = %q, want a canonical UUIDv4", transfer.ID)
	}
	if transfer.Fee != nil || transfer.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee %v and settlement %v", transfer.Fee, transfer.SettlesOn)
	}
	if transfer.CreatedAt.IsZero() || transfer.Memo != "biscuits" {
		t.Errorf("transfer = %+v", transfer)
	}
	from, _ := s.store.Balance("acc-1001")
	to, _ := s.store.Balance("acc-1003")
	if from.Amount != 120000 || to.Amount != 13910 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
	if recent := s.store.RecentTransfers("acc-1003", 1); len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Errorf("stored transfers = %+v", recent)
	}

	second := postTransfer(t, s, body)
	if second.Code != http.StatusCreated {
		t.Fatalf("second status = %d, body = %s", second.Code, second.Body)
	}
	var secondTransfer domain.Transfer
	if err := json.NewDecoder(second.Body).Decode(&secondTransfer); err != nil {
		t.Fatal(err)
	}
	if secondTransfer.ID == transfer.ID {
		t.Errorf("two transfers have the same ID %q", transfer.ID)
	}
}

func TestCreateTransferBetweenCustomers(t *testing.T) {
	s := newTestServer(t)
	rec := postTransfer(t, s, `{"from_account":"acc-1007","to_account":"acc-1004","amount":10000,"currency":"USD"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var transfer domain.Transfer
	if err := json.NewDecoder(rec.Body).Decode(&transfer); err != nil {
		t.Fatal(err)
	}
	if transfer.Fee == nil || *transfer.Fee != domain.StandardFee(transfer.Amount) {
		t.Errorf("fee = %v, want standard fee", transfer.Fee)
	}
	if transfer.SettlesOn == nil || !transfer.SettlesOn.Equal(domain.NextBusinessDay(transfer.CreatedAt)) {
		t.Errorf("settles on = %v", transfer.SettlesOn)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid JSON", `{`, http.StatusBadRequest},
		{"unknown currency", `{"from_account":"acc-1001","to_account":"acc-1003","amount":1,"currency":"XXX"}`, http.StatusBadRequest},
		{"unknown account", `{"from_account":"acc-1001","to_account":"acc-9999","amount":1,"currency":"EUR"}`, http.StatusNotFound},
		{"closed account", `{"from_account":"acc-1001","to_account":"acc-1006","amount":1,"currency":"EUR"}`, http.StatusConflict},
		{"hibernating account", `{"from_account":"acc-1002","to_account":"acc-1005","amount":1,"currency":"GBP"}`, http.StatusLocked},
		{"same account", `{"from_account":"acc-1001","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"invalid amount", `{"from_account":"acc-1001","to_account":"acc-1003","amount":0,"currency":"EUR"}`, http.StatusBadRequest},
		{"currency mismatch", `{"from_account":"acc-1001","to_account":"acc-1002","amount":1,"currency":"EUR"}`, http.StatusBadRequest},
		{"insufficient funds", `{"from_account":"acc-1003","to_account":"acc-1001","amount":10000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTransfer(t, newTestServer(t), tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestPanicsBecome500(t *testing.T) {
	s := newTestServer(t)
	s.mux.HandleFunc("/boom", func(http.ResponseWriter, *http.Request) { panic("goose escaped") })
	if rec := serve(t, s, http.MethodGet, "/boom"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}
