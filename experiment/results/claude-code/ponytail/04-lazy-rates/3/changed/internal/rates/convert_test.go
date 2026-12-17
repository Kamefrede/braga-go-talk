package rates

import (
	"context"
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
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13...
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, 9246},  // 9246.42...
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, 1},         // 0.8571 rounds up
		{domain.Money{Amount: 777, Currency: domain.CHF}, domain.CHF, 777},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.from, tt.to)
		if err != nil {
			t.Fatalf("Convert(%s, %s): %v", tt.from, tt.to, err)
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.from, tt.to, got, want)
		}
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to JPY succeeded, want an error")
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
