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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // 100.00 EUR
		{domain.Money{Amount: 10815, Currency: domain.USD}, domain.EUR, 10000},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.CHF, 10970}, // 10969.55 rounds up
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.GBP, 1},         // 0.79 rounds up
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, 12345},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.from, tt.to, err)
			continue
		}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		if got != want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.from, tt.to, got, want)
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
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}

	// Load the table before timing, so the benchmark measures steady-state conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
