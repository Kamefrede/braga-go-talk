package rates

import (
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
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // 100 EUR -> 108.15 USD
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},
		{domain.Money{Amount: 10815, Currency: domain.USD}, domain.EUR, 10000},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 1.0815/0.8571 = 1.26181...
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},  // 0.9402/1.0815 = 0.86934...
		{domain.Money{Amount: 1, Currency: domain.GBP}, domain.EUR, 1},         // 1.1667 rounds to 1
		{domain.Money{Amount: 4250, Currency: domain.CHF}, domain.CHF, 4250},
	}
	for _, tt := range tests {
		got, err := Convert(t.Context(), tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s): %v", tt.from, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, want)
		}
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR -> JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	ctx := b.Context()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
