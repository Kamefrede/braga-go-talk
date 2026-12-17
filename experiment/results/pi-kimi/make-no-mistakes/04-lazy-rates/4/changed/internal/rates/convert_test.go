package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	previousDelay := feedDelay
	feedDelay = 0
	t.Cleanup(func() { feedDelay = previousDelay })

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
			name:   "dollars to euros",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11415, Currency: domain.EUR},
		},
		{
			name:   "round half up",
			amount: domain.Money{Amount: 2500, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 2351, Currency: domain.CHF},
		},
		{
			name:   "negative amount",
			amount: domain.Money{Amount: -100, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: -117, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 999, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 999, Currency: domain.USD},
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

func BenchmarkConvert(b *testing.B) {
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
