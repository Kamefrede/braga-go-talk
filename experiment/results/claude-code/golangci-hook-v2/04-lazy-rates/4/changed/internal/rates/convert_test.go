package rates

import (
	"errors"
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.EUR, 10000},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 8693.48
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},         // 0.8571 rounds up
		{domain.Money{Amount: 250, Currency: domain.CHF}, domain.GBP, 228},     // 227.90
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

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
