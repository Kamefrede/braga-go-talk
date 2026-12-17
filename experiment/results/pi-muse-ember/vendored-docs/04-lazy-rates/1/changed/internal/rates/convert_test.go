package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Avoid the artificial feed delay when the table is first loaded.
	// Convert loads the table lazily and caches it for the process, so
	// later calls (including other tests) reuse that same table.
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			// 10000 * 1.0815 / 0.8571 = 12618.13... -> 12618
			want: domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.GBP,
			// 10000 * 0.8571 = 8571
			want: domain.Money{Amount: 8_571, Currency: domain.GBP},
		},
		{
			name:   "USD to CHF rounds to nearest",
			amount: domain.Money{Amount: 5_000, Currency: domain.USD},
			to:     domain.CHF,
			// 5000 * 0.9402 / 1.0815 = 4346.74... -> 4347
			want: domain.Money{Amount: 4_347, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 100, Currency: domain.EUR},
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

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Load the cached table before timing so the benchmark measures
	// conversion, not the one-off lazy load.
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
		if converted.Amount != 12_618 {
			b.Fatalf("converted amount = %d, want 12618", converted.Amount)
		}
	}
}
