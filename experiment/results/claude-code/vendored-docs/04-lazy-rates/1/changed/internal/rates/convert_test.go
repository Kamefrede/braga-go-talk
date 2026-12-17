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
	ctx := t.Context()

	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},  // 100.00 EUR at 0.8571
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 999, Currency: domain.GBP}, domain.CHF, 1096},    // 1095.86 rounds up
		{domain.Money{Amount: 12345, Currency: domain.USD}, domain.CHF, 10732}, // cross rate, neither side EUR
		{domain.Money{Amount: 4242, Currency: domain.USD}, domain.USD, 4242},   // same currency is unchanged
		{domain.Money{Amount: -10000, Currency: domain.EUR}, domain.GBP, -8571},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0
	ctx := t.Context()

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}

	if _, err := Convert(ctx, domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}, domain.EUR); err == nil {
		t.Error("Convert(MaxInt64 GBP, EUR) succeeded, want an overflow error")
	}
}

// TestConvertConcurrent is mostly for the race detector: many callers at once
// must all get the same answer from the one shared table.
func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0
	ctx := t.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.EUR}

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(ctx, amount, domain.GBP)
			if err != nil || got.Amount != 8571 {
				t.Errorf("Convert(%v, GBP) = %v, %v", amount, got, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}

	// Load the table before timing so the benchmark measures conversions only.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
