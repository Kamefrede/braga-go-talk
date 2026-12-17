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
		want   int64
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   10815,
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   8571,
		},
		{
			name:   "GBP to USD cross rate",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   12618, // 10000 * 1.0815 / 0.8571 = 12618.13...
		},
		{
			name:   "GBP to EUR rounds up",
			amount: domain.Money{Amount: 100, Currency: domain.GBP},
			to:     domain.EUR,
			want:   117, // 100 / 0.8571 = 116.67...
		},
		{
			name:   "USD to CHF rounds down",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.CHF,
			want:   8693, // 10000 * 0.9402 / 1.0815 = 8693.48...
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.USD,
			want:   12345,
		},
	}

	ctx := t.Context()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Currency != tt.to {
				t.Errorf("currency = %s, want %s", got.Currency, tt.to)
			}
			if got.Amount != tt.want {
				t.Errorf("Convert(%s, %s) = %d, want %d", tt.amount, tt.to, got.Amount, tt.want)
			}
		})
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0

	ctx := t.Context()
	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(ctx, domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(JPY, USD) error = %v, want ErrUnknownCurrency", err)
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm the cached table so the benchmark measures conversion, not the
	// one-off slow load.
	var err error
	convertSink, err = Convert(ctx, amount, domain.USD)
	if err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = converted
	}
}
