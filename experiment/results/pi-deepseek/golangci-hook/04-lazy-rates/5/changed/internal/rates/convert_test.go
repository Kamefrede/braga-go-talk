package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

var sink domain.Money

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := t.Context()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{
			name:   "eur to gbp",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   8_571,
		},
		{
			name:   "gbp to usd",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   12_618,
		},
		{
			name:   "eur to usd rounds down",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.USD,
			want:   108,
		},
		{
			name:   "eur to usd rounds up",
			amount: domain.Money{Amount: 500, Currency: domain.EUR},
			to:     domain.USD,
			want:   541,
		},
		{
			name:   "usd to chf",
			amount: domain.Money{Amount: 1_000, Currency: domain.USD},
			to:     domain.CHF,
			want:   869,
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12_345, Currency: domain.USD},
			to:     domain.USD,
			want:   12_345,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Currency != tt.to || got.Amount != tt.want {
				t.Errorf("Convert(%s, %s) = %s, want %d %s", tt.amount, tt.to, got, tt.want, tt.to)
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
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Load the table before the benchmark loop starts timing.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		sink = got
	}
}
