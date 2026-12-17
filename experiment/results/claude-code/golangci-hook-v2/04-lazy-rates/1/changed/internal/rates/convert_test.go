package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}},
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.GBP, domain.Money{Amount: 11254, Currency: domain.GBP}},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 1, Currency: domain.GBP}},
		{domain.Money{Amount: 999, Currency: domain.USD}, domain.USD, domain.Money{Amount: 999, Currency: domain.USD}},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.from, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing so the benchmark measures conversions,
	// not the one-off load.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
