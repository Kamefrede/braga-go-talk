package rates

import (
	"errors"
	"math"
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
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "euros to francs",
			amount: domain.Money{Amount: 5000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 4701, Currency: domain.CHF},
		},
		{
			name:   "francs to euros rounds to nearest",
			amount: domain.Money{Amount: 999, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1063, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 12345, Currency: domain.USD},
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

	t.Run("same currency keeps large amount exact", func(t *testing.T) {
		amount := domain.Money{Amount: math.MaxInt64, Currency: domain.USD}
		got, err := Convert(t.Context(), amount, domain.USD)
		if err != nil {
			t.Fatal(err)
		}
		if got != amount {
			t.Errorf("Convert(%v, USD) = %v, want %v", amount, got, amount)
		}
	})

	t.Run("unknown currency", func(t *testing.T) {
		_, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY")
		if !errors.Is(err, domain.ErrUnknownCurrency) {
			t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
		}
	})

	t.Run("converted amount out of range", func(t *testing.T) {
		amount := domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}
		if _, err := Convert(t.Context(), amount, domain.USD); err == nil {
			t.Error("Convert(MaxInt64 EUR, USD) succeeded, want an out-of-range error")
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Warm up so the one-time table load is not measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var converted domain.Money
	for b.Loop() {
		out, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		converted = out
	}
	if want := (domain.Money{Amount: 12618, Currency: domain.USD}); converted != want {
		b.Errorf("converted = %v, want %v", converted, want)
	}
}
