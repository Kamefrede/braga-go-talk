package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to USD rounds half up", domain.Money{Amount: 1000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 1082, Currency: domain.USD}},
		{"EUR to GBP", domain.Money{Amount: 1234, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 1058, Currency: domain.GBP}},
		{"EUR to CHF", domain.Money{Amount: 1000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 940, Currency: domain.CHF}},
		{"USD to EUR", domain.Money{Amount: 1000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 925, Currency: domain.EUR}},
		{"GBP to USD", domain.Money{Amount: 1000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 1262, Currency: domain.USD}},
		{"negative amount rounds away from zero", domain.Money{Amount: -1000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: -1082, Currency: domain.USD}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 12345, Currency: domain.EUR}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, domain.Currency("JPY")); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

var convertBenchmarkSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 12_345, Currency: domain.EUR}

	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertBenchmarkSink = converted
	}
}
