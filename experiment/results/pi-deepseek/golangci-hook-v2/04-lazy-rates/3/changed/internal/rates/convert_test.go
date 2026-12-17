package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := t.Context()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1234, Currency: domain.EUR},
		},
		{
			name:   "euro to dollars rounds up",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 1082, Currency: domain.USD}, // 1000 * 1.0815 = 1081.5
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD}, // 10000 * 1.0815 / 0.8571 = 12618.13...
		},
		{
			name:   "dollars to swiss francs",
			amount: domain.Money{Amount: 5000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 4347, Currency: domain.CHF}, // 5000 * 0.9402 / 1.0815 = 4346.74...
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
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
		_, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
}
