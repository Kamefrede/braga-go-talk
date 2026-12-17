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
			name:   "euros to dollars rounds half up",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 1082, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 1000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 1262, Currency: domain.USD},
		},
		{
			name:   "dollars to francs",
			amount: domain.Money{Amount: 1000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 869, Currency: domain.CHF},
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
	amount := domain.Money{Amount: 1000, Currency: domain.GBP}
	ctx := b.Context()
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
