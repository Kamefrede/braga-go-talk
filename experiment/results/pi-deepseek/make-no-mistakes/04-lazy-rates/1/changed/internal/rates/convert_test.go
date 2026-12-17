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
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11667, Currency: domain.EUR},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 79, Currency: domain.GBP},
		},
		{
			name:   "CHF to USD",
			amount: domain.Money{Amount: 1000, Currency: domain.CHF},
			to:     domain.USD,
			want:   domain.Money{Amount: 1150, Currency: domain.USD},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 1234, Currency: domain.USD},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatalf("Convert(%v, %s) error = %v", tt.amount, tt.to, err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
