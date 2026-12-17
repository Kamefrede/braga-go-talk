package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"grumblewick/internal/domain"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func postTransfer(t *testing.T, s *Server, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", &buf))
	return rec
}

func TestCreateTransfer(t *testing.T) {
	s := newTestServer(t)

	sameCustomer := postTransfer(t, s, transferRequest{
		FromAccount: "acc-1001", ToAccount: "acc-1003", Amount: 100, Currency: "EUR",
	})
	if sameCustomer.Code != http.StatusCreated {
		t.Fatalf("same-customer status = %d, body = %s", sameCustomer.Code, sameCustomer.Body)
	}
	var internal domain.Transfer
	if err := json.NewDecoder(sameCustomer.Body).Decode(&internal); err != nil {
		t.Fatal(err)
	}
	if !uuidV4Pattern.MatchString(internal.ID) {
		t.Errorf("transfer ID = %q, want UUIDv4", internal.ID)
	}
	if internal.Fee != nil || internal.SettlesOn != nil {
		t.Errorf("same-customer transfer has fee/settlement: %+v", internal)
	}
	if recent := s.store.RecentTransfers(internal.FromAccount, 1); len(recent) != 1 || recent[0].ID != internal.ID {
		t.Errorf("recorded transfers = %+v", recent)
	}

	crossCustomer := postTransfer(t, s, transferRequest{
		FromAccount: "acc-1001", ToAccount: "acc-1008", Amount: 10_000, Currency: "EUR",
	})
	if crossCustomer.Code != http.StatusCreated {
		t.Fatalf("cross-customer status = %d, body = %s", crossCustomer.Code, crossCustomer.Body)
	}
	var external domain.Transfer
	if err := json.NewDecoder(crossCustomer.Body).Decode(&external); err != nil {
		t.Fatal(err)
	}
	if external.ID == internal.ID || !uuidV4Pattern.MatchString(external.ID) {
		t.Errorf("cross-customer transfer ID = %q", external.ID)
	}
	wantFee := domain.StandardFee(external.Amount)
	if external.Fee == nil || *external.Fee != wantFee {
		t.Errorf("fee = %v, want %v", external.Fee, wantFee)
	}
	wantSettlement := domain.NextBusinessDay(external.CreatedAt)
	if external.SettlesOn == nil || !external.SettlesOn.Equal(wantSettlement) {
		t.Errorf("settles_on = %v, want %v", external.SettlesOn, wantSettlement)
	}
}

func TestCreateTransferErrors(t *testing.T) {
	tests := []struct {
		name string
		req  transferRequest
		want int
	}{
		{"same account", transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1001", Amount: 1, Currency: "EUR"}, http.StatusBadRequest},
		{"invalid amount", transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1003", Currency: "EUR"}, http.StatusBadRequest},
		{"unknown account", transferRequest{FromAccount: "acc-1001", ToAccount: "acc-9999", Amount: 1, Currency: "EUR"}, http.StatusNotFound},
		{"currency mismatch", transferRequest{FromAccount: "acc-1001", ToAccount: "acc-1002", Amount: 1, Currency: "EUR"}, http.StatusBadRequest},
		{"insufficient funds", transferRequest{FromAccount: "acc-1003", ToAccount: "acc-1001", Amount: 100_000, Currency: "EUR"}, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postTransfer(t, newTestServer(t), tt.req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}

	rec := httptest.NewRecorder()
	newTestServer(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString("{")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
