package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "euro to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "dollars back to euro",
			amount: domain.Money{Amount: 10_815, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10_000, Currency: domain.EUR},
		},
		{
			name:   "pounds to francs rounds to nearest minor unit",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.CHF,
			want:   domain.Money{Amount: 10_970, Currency: domain.CHF},
		},
		{
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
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
	ctx := context.Background()

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	if _, err := Convert(ctx, amount, domain.CHF); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.CHF); err != nil {
			b.Fatal(err)
		}
	}
}
