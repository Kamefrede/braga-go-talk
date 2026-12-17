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
			name:   "euros to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "francs to euros",
			amount: domain.Money{Amount: 12_345, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 13_130, Currency: domain.EUR},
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
	amount := domain.Money{Amount: 10_000, Currency: domain.EUR}
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
