package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to GBP", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8_571, Currency: domain.GBP}},
		{"GBP to USD", domain.Money{Amount: 10_000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12_618, Currency: domain.USD}},
		{"USD to EUR", domain.Money{Amount: 10_000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9_246, Currency: domain.EUR}},
		{"CHF to EUR", domain.Money{Amount: 999, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 1_063, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 10_000, Currency: domain.EUR}},
		{"rounds to nearest minor unit", domain.Money{Amount: 50, Currency: domain.GBP}, domain.CHF, domain.Money{Amount: 55, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR); err == nil {
		t.Error("Convert from unknown currency succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Warm the one-time load so it is not attributed to the benchmark.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		if got.Amount != 12_618 {
			b.Fatalf("Convert = %s, want 12618 USD minor units", got)
		}
	}
}
