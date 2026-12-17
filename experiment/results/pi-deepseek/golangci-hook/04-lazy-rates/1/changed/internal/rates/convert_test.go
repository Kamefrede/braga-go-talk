package rates

import (
	"errors"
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
			name:   "euro to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "euro to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 10815, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 50, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 43, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 12345, Currency: domain.CHF},
		},
		{
			name:   "negative amount",
			amount: domain.Money{Amount: -10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: -8571, Currency: domain.GBP},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10000, Currency: domain.EUR}
	if _, err := Convert(b.Context(), amount, domain.GBP); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.GBP); err != nil {
			b.Fatal(err)
		}
	}
}
