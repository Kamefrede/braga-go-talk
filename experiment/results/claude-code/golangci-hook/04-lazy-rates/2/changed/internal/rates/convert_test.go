package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"from the base currency", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.GBP, 8571},
		{"to the base currency", domain.Money{Amount: 12_345, Currency: domain.CHF}, domain.EUR, 13_130},
		{"cross rate", domain.Money{Amount: 10_000, Currency: domain.GBP}, domain.USD, 12_618},
		{"rounds down to the nearest minor unit", domain.Money{Amount: 100, Currency: domain.USD}, domain.GBP, 79},
		{"rounds up to the nearest minor unit", domain.Money{Amount: 1, Currency: domain.USD}, domain.CHF, 1},
		{"same currency", domain.Money{Amount: 4242, Currency: domain.USD}, domain.USD, 4242},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Amount != tt.want || got.Currency != tt.to {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.amount, tt.to, got, tt.want, tt.to)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(EUR, JPY) error = %v, want %v", err, domain.ErrUnknownCurrency)
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 123_456, Currency: domain.GBP}

	// Load the table before timing starts so only conversions are measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
