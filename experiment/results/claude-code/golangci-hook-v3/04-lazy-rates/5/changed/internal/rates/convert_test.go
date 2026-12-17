package rates

import (
	"errors"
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{domain.Money{Amount: 8571, Currency: domain.GBP}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},
		// 10000 * 1.0815 / 0.8571 = 12618.13...
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 100 * 0.9402 / 1.0815 = 86.93... rounds up
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 87, Currency: domain.CHF}},
		{domain.Money{Amount: 1234, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 1234, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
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
	// Load the table before timing starts so the benchmark measures
	// conversions, not the one-off load.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
