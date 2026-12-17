package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	previousDelay := feedDelay
	feedDelay = 0
	t.Cleanup(func() { feedDelay = previousDelay })

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9_246, Currency: domain.EUR},
		},
		{
			name:   "CHF to GBP",
			amount: domain.Money{Amount: 5_000, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 4_558, Currency: domain.GBP},
		},
		{
			name:   "small USD amount rounds to nearest cent",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 92, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12_345, Currency: domain.EUR},
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	t.Run("unknown source currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 100, Currency: "JPY"}, domain.USD)
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("err = %v, want ErrUnknownCurrency", err)
		}
	})
	t.Run("unknown destination currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("err = %v, want ErrUnknownCurrency", err)
		}
	})
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	previousDelay := feedDelay
	feedDelay = 0
	b.Cleanup(func() { feedDelay = previousDelay })

	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Trigger the one-time table load before timing, so the benchmark
	// measures conversions rather than the initial load.
	var err error
	convertSink, err = Convert(ctx, amount, domain.USD)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		convertSink, err = Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
}
