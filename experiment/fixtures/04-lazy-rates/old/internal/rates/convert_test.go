package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{domain.Money{Amount: 100_00, Currency: domain.EUR}, domain.GBP, 85_71},
		{domain.Money{Amount: 85_71, Currency: domain.GBP}, domain.EUR, 100_00},
		{domain.Money{Amount: 1_00, Currency: domain.USD}, domain.USD, 1_00},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.amount, tt.to)
		if err != nil {
			t.Fatal(err)
		}
		if got.Amount != tt.want || got.Currency != tt.to {
			t.Errorf("Convert(%v, %s) = %v, want %d", tt.amount, tt.to, got, tt.want)
		}
	}

	if _, err := Convert(ctx, domain.Money{Amount: 1, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to JPY succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 1_234_56, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.CHF); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.CHF); err != nil {
			b.Fatal(err)
		}
	}
}
