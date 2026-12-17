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
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "euros to francs",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9402, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 12345, Currency: domain.USD},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert() = %v, want %v", got, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
