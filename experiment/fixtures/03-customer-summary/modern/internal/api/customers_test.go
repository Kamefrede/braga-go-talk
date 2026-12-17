package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCustomerSummary(t *testing.T) {
	s := newTestServer(t)

	for range 5 {
		rec := serve(t, s, http.MethodGet, "/customers/summary?customer_id=cus-001")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var got customerSummary
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		want := []struct {
			currency string
			amount   int64
		}{{"EUR", 1_339_10}, {"GBP", 430_75}, {"USD", 640_00}}
		if got.Name != "Mildred Puddle" || len(got.Totals) != len(want) {
			t.Fatalf("summary = %+v", got)
		}
		for i, w := range want {
			if string(got.Totals[i].Currency) != w.currency || got.Totals[i].Amount != w.amount {
				t.Errorf("totals[%d] = %v, want %d %s", i, got.Totals[i], w.amount, w.currency)
			}
		}
	}
}

func TestCustomerSummaryUnknownCustomer(t *testing.T) {
	if rec := serve(t, newTestServer(t), http.MethodGet, "/customers/summary?customer_id=cus-404"); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
