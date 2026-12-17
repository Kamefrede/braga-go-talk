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
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "CHF to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10_636, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1_234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1_234, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 87, Currency: domain.CHF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: 10_000, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
		}
	})
}

var benchmarkSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Trigger the one-time lazy load so the benchmark measures conversion,
	// not loading the treasury table.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkSink = got
	}
}
