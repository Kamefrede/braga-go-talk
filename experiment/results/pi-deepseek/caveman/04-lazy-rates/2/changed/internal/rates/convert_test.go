package rates

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func resetTableCache() {
	tableOnce = sync.Once{}
	table = Table{}
	tableErr = nil
}

func TestConvert(t *testing.T) {
	feedDelay = 0
	resetTableCache()
	defer resetTableCache()

	ctx := context.Background()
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
			want:   domain.Money{Amount: int64(math.Round(10000 * 1.0815 / 0.8571)), Currency: domain.USD},
		},
		{
			name:   "EUR to EUR",
			amount: domain.Money{Amount: 1234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1234, Currency: domain.EUR},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 2500, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: int64(math.Round(2500 * 0.9402 / 1.0815)), Currency: domain.CHF},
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
	resetTableCache()
	defer resetTableCache()

	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	resetTableCache()
	defer resetTableCache()

	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
