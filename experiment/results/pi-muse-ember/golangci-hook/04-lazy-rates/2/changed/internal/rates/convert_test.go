package rates

import (
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Don't pay the real treasury feed delay; the table is loaded lazily
	// on the first Convert call in this process, so set this first.
	feedDelay = 0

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
			// 10000 * 1.0815 / 1.0000 = 10815
			want: domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "dollars to pounds rounds to nearest minor unit",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			// 10000 * 0.8571 / 1.0815 = 7925.10... -> 7925
			want: domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "pounds to euros",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.EUR,
			// 10000 * 1.0000 / 0.8571 = 11667.25... -> 11667
			want: domain.Money{Amount: 11_667, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12_345, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 12_345, Currency: domain.GBP},
		},
		{
			name:   "euros to francs",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.CHF,
			// 10000 * 0.9402 / 1.0000 = 9402
			want: domain.Money{Amount: 9_402, Currency: domain.CHF},
		},
	}

	ctx := t.Context()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatalf("Convert(%v, %s) error: %v", tt.amount, tt.to, err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error for unknown currency")
	}
}

var benchConverted domain.Money

func BenchmarkConvert(b *testing.B) {
	// Warm up so the one-off lazy load of the treasury table is not
	// included in the measured conversions.
	feedDelay = 0
	if _, err := Convert(b.Context(), domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.USD); err != nil {
		b.Fatal(err)
	}

	amount := domain.Money{Amount: 10_000, Currency: domain.USD}
	for b.Loop() {
		converted, err := Convert(b.Context(), amount, domain.GBP)
		if err != nil {
			b.Fatal(err)
		}
		benchConverted = converted
	}
}
