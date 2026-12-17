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
			name:   "euros to pounds",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 857, Currency: domain.GBP},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 1000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 1262, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 1000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 925, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 1234, Currency: domain.CHF},
		},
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
	amount := domain.Money{Amount: 1000, Currency: domain.GBP}

	// Load the table before timing the steady-state conversion path.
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
