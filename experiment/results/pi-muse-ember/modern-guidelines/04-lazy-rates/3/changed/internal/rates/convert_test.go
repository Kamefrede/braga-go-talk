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
			name:   "USD to EUR rounds to nearest minor unit",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9_246, Currency: domain.EUR},
		},
		{
			name:   "GBP to USD via EUR cross rate",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "EUR to GBP rounds up",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 10_581, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 1_050, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1_050, Currency: domain.EUR},
		},
	}

	ctx := t.Context()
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

	t.Run("unknown currency", func(t *testing.T) {
		if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
			t.Error("Convert to JPY succeeded, want an error")
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()

	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Warm up so the one-off lazy load of the rate table is not
	// attributed to the conversions being measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	var sink domain.Money
	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		sink = converted
	}
	_ = sink
}
