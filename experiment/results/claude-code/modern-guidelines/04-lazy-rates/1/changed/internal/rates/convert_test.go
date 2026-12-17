package rates

import (
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{domain.Money{Amount: 9402, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},
		// 10000 × 1.0815 / 0.8571 = 12618.13…
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 1 / 1.0815 = 0.92…, which rounds up to a whole cent.
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 1, Currency: domain.EUR}},
		{domain.Money{Amount: -5000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: -4286, Currency: domain.GBP}},
		{domain.Money{Amount: 12345, Currency: domain.USD}, domain.USD, domain.Money{Amount: 12345, Currency: domain.USD}},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s) failed: %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}

	_, err = Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}, domain.USD)
	if err == nil {
		t.Error("Convert of an overflowing amount succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Load the table up front so the benchmark measures conversions only.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
