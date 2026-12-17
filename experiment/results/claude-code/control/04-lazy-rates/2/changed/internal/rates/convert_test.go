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
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},  // 100.00 EUR at 0.8571
		{domain.Money{Amount: 8571, Currency: domain.GBP}, domain.EUR, 10000},  // and back
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 5000, Currency: domain.CHF}, domain.USD, 5751},   // 5751.44 rounds down
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, 87},      // 86.93 rounds up
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},         // 0.8571 rounds up
		{domain.Money{Amount: 12345, Currency: domain.USD}, domain.USD, 12345}, // same currency
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.from, tt.to, err)
			continue
		}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		if got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, want)
		}
	}

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
