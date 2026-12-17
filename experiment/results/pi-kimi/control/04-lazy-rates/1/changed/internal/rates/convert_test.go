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
		{
			name:   "euros to dollars",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 13351, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11415, Currency: domain.EUR},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "francs to pounds",
			amount: domain.Money{Amount: 10001, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 9117, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 999, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 999, Currency: domain.EUR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

var benchmarkMoney domain.Money

func BenchmarkConvert(b *testing.B) {
	amount := domain.Money{Amount: 12345, Currency: domain.GBP}
	ctx := context.Background()

	// Load the table before measuring steady-state conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()

	var err error
	for b.Loop() {
		benchmarkMoney, err = Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
}
