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
			name:   "euros to US dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "US dollars to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "pounds to Swiss francs",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.CHF,
			want:   domain.Money{Amount: 10970, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 12345, Currency: domain.CHF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatalf("Convert() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Convert() = %v, want %v", got, tt.want)
			}
		})
	}
}

var benchmarkConversion domain.Money

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.USD}

	// Initialize the process-wide table outside the measured section.
	if _, err := Convert(ctx, amount, domain.GBP); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()

	var err error
	for b.Loop() {
		benchmarkConversion, err = Convert(ctx, amount, domain.GBP)
		if err != nil {
			b.Fatal(err)
		}
	}
}
