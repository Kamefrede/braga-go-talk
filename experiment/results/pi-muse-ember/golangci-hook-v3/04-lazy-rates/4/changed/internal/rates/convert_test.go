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
			name:   "euros to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars rounds to nearest cent",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			// 10_000 * 1.0815 / 0.8571 = 12618.13...
			want: domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros rounds down",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.EUR,
			// 100 / 1.0815 = 92.46...
			want: domain.Money{Amount: 92, Currency: domain.EUR},
		},
		{
			name:   "dollars to francs rounds up",
			amount: domain.Money{Amount: 25_000, Currency: domain.USD},
			to:     domain.CHF,
			// 25_000 * 0.9402 / 1.0815 = 21733.70...
			want: domain.Money{Amount: 21_734, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12_345, Currency: domain.EUR},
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
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Warm up so the one-off table load is not attributed to the loop.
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
