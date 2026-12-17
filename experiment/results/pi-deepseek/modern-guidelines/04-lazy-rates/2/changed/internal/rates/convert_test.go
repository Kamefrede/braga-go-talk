package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := t.Context()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "EUR to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9402, Currency: domain.CHF},
		},
		{
			name:   "CHF to EUR",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 13130, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 1, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 500, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 500, Currency: domain.GBP},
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
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Fatalf("Convert error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before the timed loop so the benchmark measures conversion.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
