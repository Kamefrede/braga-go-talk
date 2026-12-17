package rates

import (
	"context"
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
		want   domain.Money
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 10732, Currency: domain.CHF},
		},
		{
			name:   "CHF to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10636, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 1, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 1, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 500, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 500, Currency: domain.USD},
		},
	}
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
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
}

var benchConverted domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm the cached table so the benchmark measures conversion, not loading.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		benchConverted = got
	}
}
