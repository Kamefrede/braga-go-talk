package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}},  // 9246.42
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}}, // 12618.13
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 1, Currency: domain.GBP}},         // 0.8571 rounds up
		{domain.Money{Amount: 2500, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 2500, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.from, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}

	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil { // load the table outside the timed loop
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
