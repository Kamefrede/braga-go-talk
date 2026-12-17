package rates

import (
	"context"
	"errors"
	"math"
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
		{"EUR to GBP", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{"GBP to USD rounds down", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to CHF rounds up", domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 87, Currency: domain.CHF}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 12345, Currency: domain.CHF}},
		{"negative amount", domain.Money{Amount: -10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: -10815, Currency: domain.USD}},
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
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want ErrUnknownCurrency", err)
	}

	_, err = Convert(ctx, domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD)
	if err == nil {
		t.Error("Convert(MaxInt64 EUR, USD) succeeded, want an overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Load the table before timing so the benchmark measures conversion only.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
