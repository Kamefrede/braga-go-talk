package rates

import (
	"context"
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestLoadTable(t *testing.T) {
	feedDelay = 0

	table, err := LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	if got := table.Published.Format("2006-01-02"); got != "2026-12-16" {
		t.Errorf("Published = %s", got)
	}

	rate, err := table.Rate(domain.GBP, domain.USD)
	if err != nil {
		t.Fatal(err)
	}
	if want := 1.0815 / 0.8571; math.Abs(rate-want) > 1e-9 {
		t.Errorf("Rate(GBP, USD) = %v, want %v", rate, want)
	}

	if _, err := table.Rate(domain.EUR, "JPY"); err == nil {
		t.Error("Rate(EUR, JPY) succeeded, want an error")
	}
}

func TestConvert(t *testing.T) {
	// Must be set before the first call to Convert, which triggers the
	// once-only load of the (otherwise slow) treasury table.
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "GBP to CHF rounds to nearest minor unit",
			amount: domain.Money{Amount: 12345, Currency: domain.GBP},
			to:     domain.CHF,
			want:   domain.Money{Amount: 13542, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
}

// convertSink prevents the compiler from optimising benchmark calls away.
var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	// Must be set before the first call to Convert, and the table must be
	// loaded (warm-up) before the timer starts: the once-only load is slow
	// and must not be charged to (or calibrated into) the benchmark.
	feedDelay = 0
	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = got
	}
}
