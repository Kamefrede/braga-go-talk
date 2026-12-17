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
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"eur to usd", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{"gbp to usd", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		{"usd to chf", domain.Money{Amount: 10000, Currency: domain.USD}, domain.CHF, 8693},
		{"same currency", domain.Money{Amount: 1234, Currency: domain.EUR}, domain.EUR, 1234},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Currency != tt.to || got.Amount != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.amount, tt.to, got, tt.want, tt.to)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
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
