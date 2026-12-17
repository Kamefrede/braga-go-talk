package rates

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func TestMain(m *testing.M) {
	// The table is loaded once per process, so skip the simulated feed
	// latency before any test or benchmark triggers the load.
	feedDelay = 0
	os.Exit(m.Run())
}

func TestConvertConcurrent(t *testing.T) {
	// This is the first test to touch the table, so the goroutines race to
	// trigger the load. Run with -race to check they share it safely.
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			got, err := Convert(context.Background(), domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.USD)
			if err != nil || got.Amount != 108_15 {
				t.Errorf("Convert = %v, %v", got, err)
			}
		})
	}
	wg.Wait()
}

func TestConvert(t *testing.T) {
	// Rates per EUR: GBP 0.8571, USD 1.0815, CHF 0.9402.
	tests := []struct {
		name string
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{"EUR to USD", domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.USD, 108_15},
		{"USD to EUR", domain.Money{Amount: 100_00, Currency: domain.USD}, domain.EUR, 92_46},  // 9246.417…
		{"GBP to USD", domain.Money{Amount: 100_00, Currency: domain.GBP}, domain.USD, 126_18}, // 12618.130…
		{"CHF to GBP", domain.Money{Amount: 250_00, Currency: domain.CHF}, domain.GBP, 227_90}, // 22790.363…
		{"same currency", domain.Money{Amount: 123_45, Currency: domain.CHF}, domain.CHF, 123_45},
		{"half rounds up", domain.Money{Amount: 50, Currency: domain.EUR}, domain.GBP, 43}, // 42.855 exactly
		{"negative half rounds down", domain.Money{Amount: -50, Currency: domain.EUR}, domain.GBP, -43},
		{"below half rounds down", domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1}, // 0.8571
		{"zero", domain.Money{Amount: 0, Currency: domain.USD}, domain.EUR, 0},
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

func TestConvertUnknownCurrency(t *testing.T) {
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
	_, err = Convert(t.Context(), domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR)
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert from JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 100_00, Currency: domain.GBP}
	// Load the table up front so the benchmark measures conversion only.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
