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
			name:   "USD to CHF rounds down",
			amount: domain.Money{Amount: 999, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 868, Currency: domain.CHF},
		},
		{
			name:   "EUR to CHF rounds to nearest",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 11_607, Currency: domain.CHF},
		},
		{
			name:   "EUR to GBP rounds up",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 86, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 500, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 500, Currency: domain.GBP},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Load the rate table once, before timing, so the benchmark measures
	// conversion rather than the one-off slow feed fetch.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = converted
	}
}
