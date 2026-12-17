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
		{name: "EUR to USD", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: domain.USD, want: domain.Money{Amount: 10815, Currency: domain.USD}},
		{name: "USD to GBP rounds down", amount: domain.Money{Amount: 10000, Currency: domain.USD}, to: domain.GBP, want: domain.Money{Amount: 7925, Currency: domain.GBP}},
		{name: "GBP to USD", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.USD, want: domain.Money{Amount: 12618, Currency: domain.USD}},
		{name: "CHF to EUR rounds up", amount: domain.Money{Amount: 1000, Currency: domain.CHF}, to: domain.EUR, want: domain.Money{Amount: 1064, Currency: domain.EUR}},
		{name: "same currency", amount: domain.Money{Amount: 12345, Currency: domain.GBP}, to: domain.GBP, want: domain.Money{Amount: 12345, Currency: domain.GBP}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tc.amount, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.amount, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up so the one-time table load is not charged to the benchmark.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		converted, err := Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		if converted.Amount != 12618 {
			b.Fatalf("converted = %v, want 12618 USD minor units", converted)
		}
	}
}
