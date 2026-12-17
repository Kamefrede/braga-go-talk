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
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to EUR", domain.Money{Amount: 12345, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 11415, Currency: domain.EUR}},
		{"EUR to GBP", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 8571, Currency: domain.GBP}},
		{"CHF to EUR rounds up", domain.Money{Amount: 1000, Currency: domain.CHF}, domain.EUR, domain.Money{Amount: 1064, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 4200, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 4200, Currency: domain.EUR}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
}

var sink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up the lazy load so it stays out of the measurement.
	var err error
	if sink, err = Convert(context.Background(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if sink, err = Convert(context.Background(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
