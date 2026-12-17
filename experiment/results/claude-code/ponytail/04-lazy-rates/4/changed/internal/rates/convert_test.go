package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	tests := []struct {
		in   domain.Money
		to   domain.Currency
		want int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.EUR, 10000},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13
		{domain.Money{Amount: 1, Currency: domain.USD}, domain.CHF, 1},         // 0.869 rounds up
		{domain.Money{Amount: 5000, Currency: domain.CHF}, domain.GBP, 4558},   // 4558.07
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.in, tt.to)
		if err != nil {
			t.Fatalf("Convert(%v, %s): %v", tt.in, tt.to, err)
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.in, tt.to, got, want)
		}
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to JPY succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	for b.Loop() {
		if _, err := Convert(ctx, in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
