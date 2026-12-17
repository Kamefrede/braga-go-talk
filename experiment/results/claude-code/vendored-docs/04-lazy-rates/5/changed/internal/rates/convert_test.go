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
	ctx := context.Background()

	tests := []struct {
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // exact
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13, rounds down
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, 87},      // 86.93, rounds up
		{domain.Money{Amount: 5, Currency: domain.EUR}, domain.GBP, 4},         // 4.29
		{domain.Money{Amount: 1234, Currency: domain.CHF}, domain.CHF, 1234},   // same currency
		{domain.Money{Amount: -10000, Currency: domain.EUR}, domain.GBP, -8571},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.from, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.from, tt.to, got, want)
		}
	}

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR)
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert from JPY: err = %v, want ErrUnknownCurrency", err)
	}
}

// Concurrent callers must all get the same answer from the one shared table.
func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(ctx, in, domain.USD)
			if err != nil || got.Amount != 12618 {
				t.Errorf("Convert = %s, %v; want 126.18 USD", got, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, in, domain.USD); err != nil { // load the table outside the timed loop
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
