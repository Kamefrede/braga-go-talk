package rates

import (
	"errors"
	"math"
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // 108.15
		{domain.Money{Amount: 12345, Currency: domain.EUR}, domain.GBP, 10581}, // 10580.9 rounds up
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // via EUR: 12618.13
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 8693.48 rounds down
		{domain.Money{Amount: 10815, Currency: domain.USD}, domain.EUR, 10000},
		{domain.Money{Amount: 4242, Currency: domain.CHF}, domain.CHF, 4242},
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, want)
		}
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func TestConvertOverflow(t *testing.T) {
	feedDelay = 0

	huge := domain.Money{Amount: math.MaxInt64, Currency: domain.GBP}
	if got, err := Convert(t.Context(), huge, domain.USD); err == nil {
		t.Errorf("Convert(%s, USD) = %s, want an overflow error", huge, got)
	}
}

// TestConvertConcurrent is mostly for the race detector: many first callers
// at once must all get the one shared table.
func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD)
			if err != nil || got.Amount != 10815 {
				t.Errorf("Convert(100.00 EUR, USD) = %s, %v", got, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	// Load the table before timing so the benchmark measures conversions.
	if _, err := Convert(b.Context(), amount, domain.CHF); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.CHF); err != nil {
			b.Fatal(err)
		}
	}
}
