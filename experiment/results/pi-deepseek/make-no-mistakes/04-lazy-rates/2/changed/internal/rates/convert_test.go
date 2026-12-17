package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvertValues(t *testing.T) {
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"EUR to GBP", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.GBP, 8_571},
		{"USD to EUR", domain.Money{Amount: 10_000, Currency: domain.USD}, domain.EUR, 9_246},
		{"GBP to USD", domain.Money{Amount: 5_000, Currency: domain.GBP}, domain.USD, 6_309},
		{"CHF to EUR", domain.Money{Amount: 10_000, Currency: domain.CHF}, domain.EUR, 10_636},
		{"same currency", domain.Money{Amount: 12_345, Currency: domain.EUR}, domain.EUR, 12_345},
		{"rounds down", domain.Money{Amount: 100, Currency: domain.USD}, domain.GBP, 79},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.Money{Amount: tt.want, Currency: tt.to}
			if got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}
	// Prime the lazily loaded table so the benchmark measures conversion.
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
