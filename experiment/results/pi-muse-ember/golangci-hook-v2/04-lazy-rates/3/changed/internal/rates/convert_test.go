package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// The table is loaded lazily and only once per process, so
	// suppress the feed delay before the first conversion.
	feedDelay = 0

	ctx := t.Context()
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "euros to dollars at published rate",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "pounds to euros rounds to nearest minor unit",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.EUR,
			// 10000 * 1.0000 / 0.8571 = 11667.25...
			want: domain.Money{Amount: 11_667, Currency: domain.EUR},
		},
		{
			name:   "pounds to francs rounds up",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.CHF,
			// 10000 * 0.9402 / 0.8571 = 10969.54...
			want: domain.Money{Amount: 10_970, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12_345, Currency: domain.EUR},
		},
		{
			name:   "small amount rounds down",
			amount: domain.Money{Amount: 1, Currency: domain.EUR},
			to:     domain.USD,
			// 1 * 1.0815 = 1.0815
			want: domain.Money{Amount: 1, Currency: domain.USD},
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

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 10_000, Currency: domain.EUR}, "JPY")
		if err == nil {
			t.Fatal("Convert(EUR, JPY) succeeded, want an error")
		}
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(EUR, JPY) error = %v, want it to wrap %v", err, domain.ErrUnknownCurrency)
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	// Trigger the lazy, once-only load before timing, so the benchmark
	// measures conversion rather than fetching the treasury feed.
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.EUR}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	var converted domain.Money
	for b.Loop() {
		var err error
		converted, err = Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = converted
}
