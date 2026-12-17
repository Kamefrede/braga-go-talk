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
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 8571, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "EUR to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9402, Currency: domain.CHF},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "CHF to GBP rounds to nearest",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 11254, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 4242, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 4242, Currency: domain.USD},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tc.amount, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.amount, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing so the one-off load cost is excluded.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = got
	}
}
