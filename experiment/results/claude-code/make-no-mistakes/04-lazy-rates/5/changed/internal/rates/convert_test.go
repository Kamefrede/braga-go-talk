package rates

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		// 100.00 EUR * 1.0815 = 108.15 USD
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		// 108.15 USD / 1.0815 = 100.00 EUR
		{domain.Money{Amount: 10815, Currency: domain.USD}, domain.EUR, 10000},
		// 100.00 GBP * 1.0815 / 0.8571 = 126.1813... USD
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		// 50.00 CHF * 0.8571 / 0.9402 = 45.5807... GBP
		{domain.Money{Amount: 5000, Currency: domain.CHF}, domain.GBP, 4558},
		// 0.01 EUR * 0.8571 = 0.008571 GBP, rounds up to 0.01
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},
		// 0.05 EUR * 0.8571 = 0.042855 GBP, rounds down to 0.04
		{domain.Money{Amount: 5, Currency: domain.EUR}, domain.GBP, 4},
		// -10.00 EUR * 1.0815 = -10.815 USD, rounds to -10.82 (away from zero)
		{domain.Money{Amount: -1000, Currency: domain.EUR}, domain.USD, -1082},
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, 12345},
		{domain.Money{Amount: 0, Currency: domain.USD}, domain.GBP, 0},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s) error: %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert from JPY error = %v, want ErrUnknownCurrency", err)
	}
	for _, amount := range []int64{math.MaxInt64, math.MinInt64} {
		if got, err := Convert(ctx, domain.Money{Amount: amount, Currency: domain.EUR}, domain.USD); err == nil {
			t.Errorf("Convert(%d EUR, USD) = %v, want an overflow error", amount, got)
		}
	}
}

// TestConvertConcurrent is mostly for the race detector: many callers arriving
// at once must all share one table load.
func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD)
			if err != nil {
				t.Error(err)
				return
			}
			if got.Amount != 10815 {
				t.Errorf("Convert = %v, want 108.15 USD", got)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing so the benchmark measures conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
