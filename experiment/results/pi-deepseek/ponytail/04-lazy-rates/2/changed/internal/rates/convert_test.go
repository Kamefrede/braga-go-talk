package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		name string
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to GBP", domain.Money{Amount: 12345, Currency: domain.USD}, domain.GBP, domain.Money{Amount: 9784, Currency: domain.GBP}},
		{"EUR to CHF exact", domain.Money{Amount: 5000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 4701, Currency: domain.CHF}},
		{"CHF to EUR", domain.Money{Amount: 999, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 1063, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 2500, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 2500, Currency: domain.EUR}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to JPY succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
