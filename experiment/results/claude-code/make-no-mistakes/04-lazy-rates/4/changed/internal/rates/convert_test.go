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

	tests := []struct {
		name string
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{"euro to pound", domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.GBP, 85_71},
		{"pound to dollar via the euro", domain.Money{Amount: 100_00, Currency: domain.GBP}, domain.USD, 126_18}, // 12618.13
		{"franc to euro rounds down", domain.Money{Amount: 123_45, Currency: domain.CHF}, domain.EUR, 131_30},    // 13130.18
		{"one cent rounds up", domain.Money{Amount: 1, Currency: domain.USD}, domain.EUR, 1},                     // 0.92
		{"negative amounts", domain.Money{Amount: -100_00, Currency: domain.EUR}, domain.USD, -108_15},
		{"same currency is unchanged", domain.Money{Amount: 1<<62 + 1, Currency: domain.EUR}, domain.EUR, 1<<62 + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, want)
			}
		})
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD); err == nil {
		t.Error("Convert of an overflowing amount succeeded, want an error")
	}
}

func TestConvertConcurrent(t *testing.T) {
	feedDelay = 0

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := Convert(context.Background(), domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.GBP)
			if err != nil || got.Amount != 85_71 {
				t.Errorf("Convert = %v, %v", got, err)
			}
		})
	}
	wg.Wait()
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 100_00, Currency: domain.GBP}
	// Load the table before timing so the benchmark measures steady state.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
