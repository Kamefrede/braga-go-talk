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
			name:   "euros to dollars",
			amount: domain.Money{Amount: 100_00, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 108_15, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 100_00, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 92_46, Currency: domain.EUR},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 100_00, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 126_18, Currency: domain.USD},
		},
		{
			name:   "francs to pounds with rounding",
			amount: domain.Money{Amount: 123_45, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 112_54, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 100_00, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 100_00, Currency: domain.EUR},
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
	feedDelay = 0
	amount := domain.Money{Amount: 100_00, Currency: domain.GBP}

	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
