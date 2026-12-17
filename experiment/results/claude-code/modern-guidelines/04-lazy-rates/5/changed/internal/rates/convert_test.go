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
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to CHF", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		// 10000 × 1.0815 / 0.8571 = 12618.13…
		{"GBP to USD rounds down", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 999 / 1.0815 = 923.71…
		{"USD to EUR rounds up", domain.Money{Amount: 999, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 924, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.USD}, domain.USD, domain.Money{Amount: 12345, Currency: domain.USD}},
		{"negative amount", domain.Money{Amount: -10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: -8571, Currency: domain.GBP}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert to JPY: err = %v, want ErrUnknownCurrency", err)
		}
	})

	t.Run("overflow", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}, domain.USD)
		if err == nil {
			t.Error("Convert(MaxInt64 GBP, USD) succeeded, want an overflow error")
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
