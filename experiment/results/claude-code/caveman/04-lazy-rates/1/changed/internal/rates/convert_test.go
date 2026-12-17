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
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to GBP", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to GBP", domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, domain.Money{Amount: 7925, Currency: domain.GBP}},
		{"CHF to EUR", domain.Money{Amount: 9402, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.USD}, domain.USD, domain.Money{Amount: 12345, Currency: domain.USD}},
		{"rounds up to nearest minor unit", domain.Money{Amount: 1, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 1, Currency: domain.CHF}},
		{"rounds down to nearest minor unit", domain.Money{Amount: 1, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 1, Currency: domain.EUR}},
		{"negative", domain.Money{Amount: -10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: -12618, Currency: domain.USD}},
		{"zero", domain.Money{Amount: 0, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 0, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0
	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func TestConvertOverflow(t *testing.T) {
	feedDelay = 0
	_, err := Convert(context.Background(), domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD)
	if err == nil {
		t.Error("Convert succeeded, want an overflow error")
	}
}

func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP)
			if err != nil {
				t.Error(err)
				return
			}
			if got.Amount != 8571 {
				t.Errorf("Amount = %d, want 8571", got.Amount)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Load the table before timing so the benchmark measures conversion only.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
