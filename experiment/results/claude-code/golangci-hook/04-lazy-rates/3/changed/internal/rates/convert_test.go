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
		{domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.USD, 108_15},
		{domain.Money{Amount: 100_00, Currency: domain.USD}, domain.EUR, 92_46},  // 9246.42
		{domain.Money{Amount: 100_00, Currency: domain.GBP}, domain.USD, 126_18}, // 12618.13
		{domain.Money{Amount: 50_00, Currency: domain.CHF}, domain.GBP, 45_58},   // 4558.07
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.EUR, 1},           // 0.92 rounds up
		{domain.Money{Amount: 42_00, Currency: domain.GBP}, domain.GBP, 42_00},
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
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 1234_56, Currency: domain.GBP}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
