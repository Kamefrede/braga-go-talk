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
		want int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 8693.48 rounds down
		{domain.Money{Amount: 1, Currency: domain.GBP}, domain.EUR, 1},         // 1.17 rounds down
		{domain.Money{Amount: 1234, Currency: domain.CHF}, domain.CHF, 1234},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.from, tt.to)
		if err != nil {
			t.Fatalf("Convert(%v, %s): %v", tt.from, tt.to, err)
		}
		if got != (domain.Money{Amount: tt.want, Currency: tt.to}) {
			t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.from, tt.to, got, tt.want, tt.to)
		}
	}

	_, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
