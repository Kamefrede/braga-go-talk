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
		name string
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{"same currency is unchanged", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.EUR, 12345},
		{"from the euro", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{"to the euro", domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, 9246},                  // 9246.42
		{"cross rate rounds down", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},      // 12618.13
		{"cross rate rounds up", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.CHF, 10970},        // 10969.55
		{"single minor units round to nearest", domain.Money{Amount: 3, Currency: domain.EUR}, domain.GBP, 3}, // 2.5713
		{"negative amounts", domain.Money{Amount: -10000, Currency: domain.EUR}, domain.USD, -10815},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.from, tt.to)
			if err != nil {
				t.Fatalf("Convert(%v, %s) error: %v", tt.from, tt.to, err)
			}
			if got.Amount != tt.want || got.Currency != tt.to {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.from, tt.to, got, tt.want, tt.to)
			}
		})
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want %v", err, domain.ErrUnknownCurrency)
	}

	_, err = Convert(ctx, domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}, domain.USD)
	if err == nil {
		t.Error("Convert of MaxInt64 GBP to USD succeeded, want an overflow error")
	}
}

func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()
	from := domain.Money{Amount: 10000, Currency: domain.GBP}

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(ctx, from, domain.USD)
			if err != nil {
				t.Errorf("Convert error: %v", err)
				return
			}
			if got.Amount != 12618 {
				t.Errorf("Convert(%v, USD) = %v, want 126.18 USD", from, got)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	from := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing starts so the one-off load is not measured.
	if _, err := Convert(ctx, from, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, from, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
