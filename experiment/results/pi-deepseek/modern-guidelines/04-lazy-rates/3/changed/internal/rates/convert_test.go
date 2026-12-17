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
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "CHF to EUR rounds",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 13130, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 500, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 500, Currency: domain.EUR},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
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
