package rates

import (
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
			name:   "euros to US dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "US dollars to pounds with rounding",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name:   "pounds to Swiss francs with rounding",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.CHF,
			want:   domain.Money{Amount: 10970, Currency: domain.CHF},
		},
		{
			name:   "negative amount rounds away from zero",
			amount: domain.Money{Amount: -1050, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: -1136, Currency: domain.USD},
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
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm the process-lifetime cache so the benchmark measures conversion.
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
