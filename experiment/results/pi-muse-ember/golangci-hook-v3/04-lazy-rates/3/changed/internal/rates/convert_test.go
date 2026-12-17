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
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "euros to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "pounds to dollars rounds to nearest minor unit",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros rounds down",
			amount: domain.Money{Amount: 5000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 4623, Currency: domain.EUR},
		},
		{
			name:   "dollars to francs rounds up",
			amount: domain.Money{Amount: 9999, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
		},
	}

	ctx := t.Context()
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

	t.Run("unknown from-currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD)
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(JPY) error = %v, want ErrUnknownCurrency", err)
		}
	})

	t.Run("unknown to-currency", func(t *testing.T) {
		_, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(to JPY) error = %v, want ErrUnknownCurrency", err)
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the rate table once, before timing, so the benchmark measures
	// conversions rather than the slow first load.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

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
