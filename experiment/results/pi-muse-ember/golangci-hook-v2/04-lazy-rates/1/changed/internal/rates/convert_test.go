package rates

import (
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// Don't pay the treasury feed delay when the table is first loaded.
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
			name:   "GBP to USD via EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "USD to GBP via EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "EUR to CHF rounds to nearest minor unit",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 11_607, Currency: domain.CHF},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 5_000, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 5_000, Currency: domain.USD},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tc.amount, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.amount, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	// As in TestConvert, avoid the feed delay on the first (loading) call;
	// later calls reuse the cached table, which is what this benchmarks.
	feedDelay = 0

	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}
	var converted domain.Money
	for b.Loop() {
		var err error
		converted, err = Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = converted
}
