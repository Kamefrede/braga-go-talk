package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Don't make the (one-time) first load wait on the simulated feed delay.
	feedDelay = 0

	// Expected amounts are amount * (to per EUR) / (from per EUR) using
	// treasury.csv, rounded to the nearest minor unit:
	// EUR 1.0000, GBP 0.8571, USD 1.0815, CHF 0.9402.
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 2500, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 2173, Currency: domain.CHF},
		},
		{
			name:   "CHF to GBP rounds up",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 11254, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 100, Currency: domain.EUR},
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
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
			t.Error("Convert to JPY succeeded, want an error")
		}
		if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: "JPY"}, domain.USD); err == nil {
			t.Error("Convert from JPY succeeded, want an error")
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	// Don't make the (one-time) first load wait on the simulated feed delay.
	feedDelay = 0

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up so the one-time table load is excluded from the measurement.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	var sink domain.Money
	for i := 0; i < b.N; i++ {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		sink = converted
	}
	_ = sink
}
