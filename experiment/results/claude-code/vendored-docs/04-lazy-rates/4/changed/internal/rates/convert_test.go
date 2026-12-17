package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		name string
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{"same currency", domain.Money{Amount: 12345, Currency: domain.GBP}, domain.GBP, domain.Money{Amount: 12345, Currency: domain.GBP}},
		{"from euro", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{"to euro", domain.Money{Amount: 8571, Currency: domain.GBP}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},
		// 10000 * 1.0815 / 0.8571 = 12618.13...
		{"cross rate rounds down", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 10000 * 0.9402 / 1.0815 = 8693.48...
		{"cross rate rounds down again", domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 8693, Currency: domain.CHF}},
		// 7 * 1.0815 = 7.5705
		{"small amount rounds up", domain.Money{Amount: 7, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 8, Currency: domain.USD}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Convert(t.Context(), tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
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
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table up front so the benchmark measures steady-state
	// conversions, not the one-time load.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
