package rates

import (
	"context"
	"errors"
	"math"
	"os"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func TestMain(m *testing.M) {
	// Skip the simulated file-share delay before anything loads the table.
	feedDelay = 0
	os.Exit(m.Run())
}

func TestConvert(t *testing.T) {
	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		// 10000 * 1.0815 / 0.8571 = 12618.13...
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		// 100 * 0.9402 / 1.0815 = 86.93... rounds up.
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 87, Currency: domain.CHF}},
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 12345, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s) failed: %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
		}
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func TestConvertOverflow(t *testing.T) {
	_, err := Convert(context.Background(), domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD)
	if err == nil {
		t.Error("Convert of MaxInt64 EUR to USD succeeded, want an overflow error")
	}
}

func TestConvertConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP)
			if err != nil || got.Amount != 8571 {
				t.Errorf("Convert = %v, %v", got, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Load the table outside the timed loop.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
