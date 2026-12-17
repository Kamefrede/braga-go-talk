package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type transferResponse struct {
	ID  string `json:"id"`
	Fee *struct {
		Amount int64 `json:"amount"`
	} `json:"fee"`
	SettlesOn *string `json:"settles_on"`
}

func postTransfer(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", strings.NewReader(body)))
	return rec
}

func TestCreateTransferBetweenOwnAccounts(t *testing.T) {
	rec := postTransfer(t, newTestServer(t), `{"from_account":"acc-1001","to_account":"acc-1003","amount":1000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got transferResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !uuidPattern.MatchString(got.ID) {
		t.Errorf("id %q is not a version 4 UUID", got.ID)
	}
	if got.Fee != nil || got.SettlesOn != nil {
		t.Errorf("own-account transfer has fee %v and settlement %v", got.Fee, got.SettlesOn)
	}
}

func TestCreateTransferToAnotherCustomer(t *testing.T) {
	rec := postTransfer(t, newTestServer(t), `{"from_account":"acc-1001","to_account":"acc-1008","amount":100000,"currency":"EUR"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got transferResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Fee == nil || got.Fee.Amount != 500 || got.SettlesOn == nil {
		t.Errorf("transfer = %+v, want a 5.00 fee and a settlement date", got)
	}
}

func TestCreateTransferRejects(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		body string
		want int
	}{
		{`not json`, http.StatusBadRequest},
		{`{"from_account":"acc-1003","to_account":"acc-1001","amount":100000000,"currency":"EUR"}`, http.StatusUnprocessableEntity},
		{`{"from_account":"acc-9999","to_account":"acc-1001","amount":1,"currency":"EUR"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		if rec := postTransfer(t, s, tt.body); rec.Code != tt.want {
			t.Errorf("POST %s status = %d, want %d", tt.body, rec.Code, tt.want)
		}
	}
}
