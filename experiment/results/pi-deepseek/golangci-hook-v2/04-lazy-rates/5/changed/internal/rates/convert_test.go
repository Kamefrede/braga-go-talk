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
			name:   "euro to dollar",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "pound to euro rounds to nearest minor unit",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11667, Currency: domain.EUR},
		},
		{
			name:   "dollar to swiss franc",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "swiss franc to euro",
			amount: domain.Money{Amount: 9402, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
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

func TestConvertUnknownCurrency(t *testing.T) {
	got, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR)
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Fatalf("Convert error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
	if got != (domain.Money{}) {
		t.Errorf("Convert result = %v, want zero money", got)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.EUR}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
