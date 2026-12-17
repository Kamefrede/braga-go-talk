package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"same currency", domain.Money{Amount: 12_345, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 12_345, Currency: domain.EUR}},
		{"euros to dollars", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10_815, Currency: domain.USD}},
		{"dollars to euros", domain.Money{Amount: 10_000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9_246, Currency: domain.EUR}},
		{"pounds to dollars", domain.Money{Amount: 10_000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12_618, Currency: domain.USD}},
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
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
