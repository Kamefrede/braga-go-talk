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
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11_667, Currency: domain.EUR},
		},
		{
			name:   "USD to CHF rounds to nearest minor unit",
			amount: domain.Money{Amount: 9_999, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8_693, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 12_345, Currency: domain.GBP},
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
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
}

var sink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Trigger the one-off table load so it is not counted in the loop.
	var err error
	sink, err = Convert(ctx, amount, domain.USD)
	if err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		sink, err = Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
}
