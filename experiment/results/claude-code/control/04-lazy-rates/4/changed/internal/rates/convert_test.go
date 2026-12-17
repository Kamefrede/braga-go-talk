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
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, 9402},
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.GBP, 11254}, // 11253.88, rounds up
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.EUR, 1},         // 0.92, rounds up
		{domain.Money{Amount: 500, Currency: domain.USD}, domain.USD, 500},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
		}
	}

	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing so the benchmark measures steady-state conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
