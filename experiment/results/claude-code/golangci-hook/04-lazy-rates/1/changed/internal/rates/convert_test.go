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
		want   int64
	}{
		// 100.00 EUR at 0.9402 CHF per EUR.
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, 9402},
		// 100.00 GBP is 12618.13... cents; rounds down.
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		// 0.50 USD is 39.62... pence; rounds up.
		{domain.Money{Amount: 50, Currency: domain.USD}, domain.GBP, 40},
		// Converting into the same currency changes nothing.
		{domain.Money{Amount: 1234, Currency: domain.CHF}, domain.CHF, 1234},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}

	_, err = Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}, domain.USD)
	if err == nil {
		t.Error("Convert(MaxInt64 GBP, USD) succeeded, want an overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
