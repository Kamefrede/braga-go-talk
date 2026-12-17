package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Don't let the one-time lazy load (see BenchmarkConvert) slow the test
	// down. If another test has already loaded the table this has no effect.
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   10_815, // 10000 * 1.0815
		},
		{
			name:   "USD to GBP rounds down",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   7_925, // 10000 * 0.8571 / 1.0815 = 7925.10...
		},
		{
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   11_667, // 10000 / 0.8571 = 11667.25...
		},
		{
			name:   "CHF to USD rounds down",
			amount: domain.Money{Amount: 12_345, Currency: domain.CHF},
			to:     domain.USD,
			want:   14_200, // 12345 * 1.0815 / 0.9402 = 14200.29...
		},
		{
			name:   "USD to CHF rounds up",
			amount: domain.Money{Amount: 9_999, Currency: domain.USD},
			to:     domain.CHF,
			want:   8_693, // 9999 * 0.9402 / 1.0815 = 8692.61...
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 500, Currency: domain.GBP},
			to:     domain.GBP,
			want:   500,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Currency != tt.to {
				t.Errorf("Currency = %s, want %s", got.Currency, tt.to)
			}
			if got.Amount != tt.want {
				t.Errorf("Convert(%s, %s) = %d, want %d", tt.amount, tt.to, got.Amount, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	// Warm up so the one-time lazy load of the (slow) treasury table is not
	// included in the measurement; the benchmark measures conversion itself.
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = converted
	}
}
