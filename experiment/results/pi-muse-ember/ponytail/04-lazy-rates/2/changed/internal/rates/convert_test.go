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
		want   int64
	}{
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		{"USD to EUR", domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, 9246},
		{"USD to GBP rounds down", domain.Money{Amount: 100, Currency: domain.USD}, domain.GBP, 79},
		{"CHF to GBP", domain.Money{Amount: 12345, Currency: domain.CHF}, domain.GBP, 11254},
		{"same currency", domain.Money{Amount: 500, Currency: domain.EUR}, domain.EUR, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Amount != tt.want || got.Currency != tt.to {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.amount, tt.to, got, tt.want, tt.to)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = got
	}
}
