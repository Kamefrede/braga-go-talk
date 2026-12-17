package rates

import (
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},  // 100 * 0.8571
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 12345, Currency: domain.USD}, domain.CHF, 10732}, // 10732.10
		{domain.Money{Amount: 1, Currency: domain.GBP}, domain.EUR, 1},         // 1.17 cents
		{domain.Money{Amount: 3, Currency: domain.EUR}, domain.GBP, 3},         // 2.57 rounds up
		{domain.Money{Amount: 999, Currency: domain.CHF}, domain.CHF, 999},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD)
			if err != nil {
				t.Error(err)
				return
			}
			if got.Amount != 10815 {
				t.Errorf("got %v, want 108.15 USD", got)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	// Make sure the one-time table load isn't part of the measurement.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
