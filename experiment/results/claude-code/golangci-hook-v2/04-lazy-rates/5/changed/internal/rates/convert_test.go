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
		// 100.00 EUR * 1.0815 = 108.15 USD
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		// 100.00 GBP * 1.0815 / 0.8571 = 126.1813... USD
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 1.00 USD * 0.9402 / 1.0815 = 0.8693... CHF, rounds up
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 87, Currency: domain.CHF}},
		// 0.01 GBP * 1 / 0.8571 = 0.0116... EUR, rounds down
		{domain.Money{Amount: 1, Currency: domain.GBP}, domain.EUR, domain.Money{Amount: 1, Currency: domain.EUR}},
		// Same currency is a no-op.
		{domain.Money{Amount: 4242, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 4242, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(1.00 EUR, JPY) error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing starts, so the benchmark measures
	// conversions rather than the one-off load.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
