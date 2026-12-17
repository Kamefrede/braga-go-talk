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
			name:   "euros to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "euros to dollars rounds to nearest minor unit",
			amount: domain.Money{Amount: 2500, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 2704, Currency: domain.USD},
		},
		{
			name:   "francs to pounds",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 11254, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 10000, Currency: domain.GBP},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert from JPY error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: -100, Currency: domain.EUR}, domain.GBP); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Errorf("Convert negative amount error = %v, want ErrInvalidAmount", err)
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()

	// Warm up so the one-off lazy load of the rate table is not measured.
	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = converted
	}
}
