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
		want   domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}}, // 12618.13
		{domain.Money{Amount: 12345, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 13130, Currency: domain.EUR}}, // 13130.18
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.CHF, domain.Money{Amount: 1, Currency: domain.CHF}},         // 0.87 rounds up
		{domain.Money{Amount: 4242, Currency: domain.USD}, domain.USD, domain.Money{Amount: 4242, Currency: domain.USD}},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing starts so the benchmark measures conversion.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
