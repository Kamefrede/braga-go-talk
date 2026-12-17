package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Avoid the real feed delay; the table is loaded lazily on first use
	// and cached for the rest of the process.
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "euros to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars rounds to nearest minor unit",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros rounds to nearest minor unit",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12345, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 12345, Currency: domain.GBP},
		},
	}

	ctx := context.Background()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(ctx, tc.amount, tc.to)
			if err != nil {
				t.Fatalf("Convert(%v, %s) error: %v", tc.amount, tc.to, err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.amount, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want wrapping ErrUnknownCurrency", err)
	}
	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(JPY, USD) error = %v, want wrapping ErrUnknownCurrency", err)
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	// Avoid the real feed delay on the first (lazy, one-time) load; it is
	// not part of what is being measured on later iterations.
	feedDelay = 0

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = converted
	}
}
