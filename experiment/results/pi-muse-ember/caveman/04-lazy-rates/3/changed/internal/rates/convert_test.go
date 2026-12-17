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
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 5000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 3963, Currency: domain.GBP},
		},
		{
			name:   "EUR to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9402, Currency: domain.CHF},
		},
		{
			name:   "CHF to USD rounds to nearest minor unit",
			amount: domain.Money{Amount: 2500, Currency: domain.CHF},
			to:     domain.USD,
			want:   domain.Money{Amount: 2876, Currency: domain.USD},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 1234, Currency: domain.GBP},
		},
		{
			name:   "USD to EUR rounds down",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 92, Currency: domain.EUR},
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

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR to JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	// Trigger the one-time table load before timing, so the benchmark
	// measures conversions, not the slow load.
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(context.Background(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		converted, err := Convert(context.Background(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = converted
	}
}
