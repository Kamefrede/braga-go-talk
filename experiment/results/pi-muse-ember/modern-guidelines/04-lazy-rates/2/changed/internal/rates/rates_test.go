package rates

import (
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
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12_618, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10_815, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10_000, Currency: domain.EUR},
		},
		{
			name:   "USD to GBP",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12_345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12_345, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 101, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 109, Currency: domain.USD},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 10_000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR to JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}

	// Warm up the lazy, one-time table load so the benchmark measures
	// conversion rather than loading. Setup before b.Loop is not timed.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = converted
	}
}
