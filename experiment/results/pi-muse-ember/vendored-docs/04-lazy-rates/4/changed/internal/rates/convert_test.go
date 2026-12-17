package rates

import (
	"context"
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
			name:   "euros to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			// 10000 * 1.0815 / 0.8571 = 12618.13...
			want: domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros rounds to nearest",
			amount: domain.Money{Amount: 2500, Currency: domain.USD},
			to:     domain.EUR,
			// 2500 * 1.0000 / 1.0815 = 2311.60...
			want: domain.Money{Amount: 2312, Currency: domain.EUR},
		},
		{
			name:   "francs to pounds",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.GBP,
			// 12345 * 0.8571 / 0.9402 = 11253.88...
			want: domain.Money{Amount: 11254, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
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

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR -> JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up the lazy load so it is not measured as part of the benchmark.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = converted
	}
}
