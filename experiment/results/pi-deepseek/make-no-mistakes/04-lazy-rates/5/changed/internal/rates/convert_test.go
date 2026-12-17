package rates

import (
	"context"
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
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "EUR to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9402, Currency: domain.CHF},
		},
		{
			name:   "CHF to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 9116, Currency: domain.GBP},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, domain.USD); err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
