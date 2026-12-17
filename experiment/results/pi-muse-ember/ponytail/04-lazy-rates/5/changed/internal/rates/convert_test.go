package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0 // avoid the real feed delay; the table is loaded once, on first Convert

	tests := []struct {
		name string
		in   domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{"GBP to USD rounds down", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to EUR", domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}},
		{"GBP to EUR rounds up", domain.Money{Amount: 999, Currency: domain.GBP}, domain.EUR, domain.Money{Amount: 1166, Currency: domain.EUR}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 12345, Currency: domain.EUR}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tc.in, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.in, tc.to, got, tc.want)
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

	// Warm up so the once-only table load is excluded from the measurement.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
