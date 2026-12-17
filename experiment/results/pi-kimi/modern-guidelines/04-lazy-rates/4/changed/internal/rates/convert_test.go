package rates

import (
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
			name:   "euros to dollars rounds up",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 1082, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 1000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 925, Currency: domain.EUR},
		},
		{
			name:   "pounds to francs",
			amount: domain.Money{Amount: 1234, Currency: domain.GBP},
			to:     domain.CHF,
			want:   domain.Money{Amount: 1354, Currency: domain.CHF},
		},
		{
			name:   "francs to pounds",
			amount: domain.Money{Amount: 250, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 228, Currency: domain.GBP},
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

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 1234, Currency: domain.GBP}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
