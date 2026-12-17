package rates

import (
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
	feedDelay = 0
	ctx := t.Context()

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		{"USD to GBP", domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, 7925},
		{"EUR to CHF", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, 9402},
		{"CHF to EUR", domain.Money{Amount: 10000, Currency: domain.CHF}, domain.EUR, 10636},
		{"rounds to nearest minor unit", domain.Money{Amount: 100, Currency: domain.EUR}, domain.GBP, 86},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.GBP}, domain.GBP, 12345},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.Money{Amount: tt.want, Currency: tt.to}
			if got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 100_000, Currency: domain.GBP}

	// Warm the lazily loaded table so loading is not part of the benchmark.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
