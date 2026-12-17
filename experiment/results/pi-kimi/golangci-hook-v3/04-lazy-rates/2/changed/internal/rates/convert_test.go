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
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9_246, Currency: domain.EUR},
		},
		{
			name:   "euros to francs rounds up",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 11_607, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1_234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1_234, Currency: domain.EUR},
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
	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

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
