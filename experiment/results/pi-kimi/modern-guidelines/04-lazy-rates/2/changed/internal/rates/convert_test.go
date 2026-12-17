package rates

import (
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
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
		},
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 108, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 92, Currency: domain.EUR},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 100, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 126, Currency: domain.USD},
		},
		{
			name:   "CHF to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10636, Currency: domain.EUR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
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
	ctx := b.Context()
	amount := domain.Money{Amount: 100, Currency: domain.GBP}

	// Load the table before the benchmark loop so the slow initial load is not measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
