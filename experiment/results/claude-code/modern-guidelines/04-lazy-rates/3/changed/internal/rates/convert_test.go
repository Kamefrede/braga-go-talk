package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.EUR, 10000},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.130...
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 8693.481...
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},         // 0.8571 rounds up
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.GBP, 11254}, // 11253.881...
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if got.Amount != tt.want || got.Currency != tt.to {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got,
				domain.Money{Amount: tt.want, Currency: tt.to})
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
	amount := domain.Money{Amount: 12345, Currency: domain.GBP}
	// Load the table up front so the one-off load isn't part of the timing.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
