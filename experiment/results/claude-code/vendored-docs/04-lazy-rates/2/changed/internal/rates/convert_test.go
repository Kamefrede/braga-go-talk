package rates

import (
	"context"
	"errors"
	"sync"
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},  // 100.00 EUR * 0.8571
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.EUR, 11667}, // 116.672...
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 126.181...
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, 87},      // 0.8693... rounds up
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},         // 0.8571 rounds up
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, 12345}, // same currency
	}
	for _, tt := range tests {
		t.Run(string(tt.amount.Currency)+"->"+string(tt.to), func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
			}
		})
	}

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
		}
	})

	t.Run("concurrent callers", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 50 {
			wg.Go(func() {
				got, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD)
				if err != nil {
					t.Error(err)
					return
				}
				if got.Amount != 10815 {
					t.Errorf("Convert(100.00 EUR, USD) = %v, want 108.15 USD", got)
				}
			})
		}
		wg.Wait()
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Make sure the one-time table load isn't part of the measurement.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
