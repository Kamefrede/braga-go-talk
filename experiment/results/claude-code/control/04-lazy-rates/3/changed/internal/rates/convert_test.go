package rates

import (
	"context"
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"EUR to GBP", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},   // 12618.13
		{"USD to CHF", domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},    // 8693.48
		{"CHF to EUR rounds up", domain.Money{Amount: 1, Currency: domain.CHF}, domain.EUR, 1}, // 1.0636
		{"same currency", domain.Money{Amount: 4242, Currency: domain.USD}, domain.USD, 4242},
		{"negative", domain.Money{Amount: -10000, Currency: domain.EUR}, domain.GBP, -8571},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("err = %v, want %v", err, domain.ErrUnknownCurrency)
		}
	})

	t.Run("overflow", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD)
		if err == nil {
			t.Error("converting MaxInt64 EUR to USD succeeded, want an overflow error")
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil { // load the table outside the timer
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
