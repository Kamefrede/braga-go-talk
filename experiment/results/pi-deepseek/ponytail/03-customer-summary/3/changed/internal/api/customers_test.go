package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"grumblewick/internal/domain"
)

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)
	rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var body customerSummary
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.CustomerID != "cus-001" || body.Name != "Mildred Puddle" {
		t.Errorf("customer = %q, %q", body.CustomerID, body.Name)
	}
	want := []domain.Money{
		{Amount: 133910, Currency: domain.EUR},
		{Amount: 43075, Currency: domain.GBP},
		{Amount: 64000, Currency: domain.USD},
	}
	if len(body.Balances) != len(want) {
		t.Fatalf("balances = %+v", body.Balances)
	}
	for i := range want {
		if body.Balances[i] != want[i] {
			t.Errorf("balances[%d] = %+v, want %+v", i, body.Balances[i], want[i])
		}
	}
}

func TestCustomerSummaryErrors(t *testing.T) {
	s := newTestServer(t)
	tests := []struct {
		target string
		want   int
	}{
		{"/customers/summary", http.StatusBadRequest},
		{"/customers/summary?customer_id=cus-404", http.StatusNotFound},
	}
	for _, tt := range tests {
		if rec := serve(t, s, http.MethodGet, tt.target); rec.Code != tt.want {
			t.Errorf("GET %s status = %d, want %d", tt.target, rec.Code, tt.want)
		}
	}
}
