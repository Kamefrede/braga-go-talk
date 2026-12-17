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
			name:   "dollars to euros rounds down",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "pounds to euros rounds up",
			amount: domain.Money{Amount: 2500, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 2917, Currency: domain.EUR},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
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

	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before timing so the benchmark measures conversion,
	// not the one-off treasury load.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		if converted.Currency != domain.USD {
			b.Fatalf("converted currency = %s, want USD", converted.Currency)
		}
	}
}
