package rates

import (
	"errors"
	"os"
	"testing"

	"grumblewick/internal/domain"
)

func TestMain(m *testing.M) {
	// The treasury table is loaded once per process, so the feed delay has to
	// be switched off before any test or benchmark triggers that load.
	feedDelay = 0
	os.Exit(m.Run())
}

func TestConvert(t *testing.T) {
	tests := []struct {
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},  // 12618.13
		{domain.Money{Amount: 12345, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 10732, Currency: domain.CHF}},  // 10732.10
		{domain.Money{Amount: 10815, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},  // exact inverse
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 1, Currency: domain.GBP}},          // 0.8571 rounds up
		{domain.Money{Amount: 999, Currency: domain.GBP}, domain.GBP, domain.Money{Amount: 999, Currency: domain.GBP}},      // same currency
		{domain.Money{Amount: -10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: -9402, Currency: domain.CHF}}, // negative amounts
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.from, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	// Load the table up front so the benchmark measures conversions only.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
