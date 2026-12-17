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
			name:   "euros to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10_815, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "francs to euros",
			amount: domain.Money{Amount: 10_000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10_636, Currency: domain.EUR},
		},
		{
			name:   "dollars to francs rounds down",
			amount: domain.Money{Amount: 2_500, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 2_173, Currency: domain.CHF},
		},
		{
			name:   "euros to francs rounds to nearest",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 94, Currency: domain.CHF},
		},
		{
			name:   "single cent rounds up",
			amount: domain.Money{Amount: 1, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 1, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 1_234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1_234, Currency: domain.EUR},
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
		t.Error("Convert(EUR to JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}
	var converted domain.Money
	for b.Loop() {
		result, err := Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		converted = result
	}
	_ = converted
}
