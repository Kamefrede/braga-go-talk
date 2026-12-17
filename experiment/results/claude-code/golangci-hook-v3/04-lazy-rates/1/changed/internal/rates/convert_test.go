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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // 100.00 EUR * 1.0815
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},  // 100.00 EUR * 0.8571
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 100.00 * 1.0815/0.8571 = 126.181...
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 100.00 * 0.9402/1.0815 = 86.934...
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.EUR, 1},         // 0.92 rounds up to 1
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.CHF, 12345}, // same currency
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.amount, tt.to, err)
			continue
		}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		if got != want {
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
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
