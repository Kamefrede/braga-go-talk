package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Avoid LoadTable's simulated fetch delay if this is the first call
	// to trigger the lazy load in this process.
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
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8_571, Currency: domain.GBP},
		},
		{
			name:   "CHF to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10_636, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_345, Currency: domain.USD},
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

	if _, err := Convert(ctx, domain.Money{Amount: 10_000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
	if _, err := Convert(ctx, domain.Money{Amount: 10_000, Currency: "JPY"}, domain.USD); err == nil {
		t.Error("Convert(JPY, USD) succeeded, want an error")
	}
}

var benchmarkSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Trigger (and pay for) the one-time lazy load before timing, so the
	// benchmark measures steady-state conversion against the cached table.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkSink = got
	}
}
