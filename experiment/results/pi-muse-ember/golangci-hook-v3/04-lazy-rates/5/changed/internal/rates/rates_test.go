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

	// Rates per EUR from treasury.csv: EUR 1.0000, GBP 0.8571, USD 1.0815, CHF 0.9402.
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to USD", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10_815, Currency: domain.USD}},
		{"GBP to USD", domain.Money{Amount: 10_000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12_618, Currency: domain.USD}},
		{"USD to GBP", domain.Money{Amount: 10_000, Currency: domain.USD}, domain.GBP, domain.Money{Amount: 7_925, Currency: domain.GBP}},
		{"CHF to GBP rounds to nearest minor unit", domain.Money{Amount: 12_345, Currency: domain.CHF}, domain.GBP, domain.Money{Amount: 11_254, Currency: domain.GBP}},
		{"same currency is unchanged", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 10_000, Currency: domain.EUR}},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 10_000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.GBP}
	var converted domain.Money
	for b.Loop() {
		var err error
		converted, err = Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
	if want := (domain.Money{Amount: 12_618, Currency: domain.USD}); converted != want {
		b.Errorf("converted = %v, want %v", converted, want)
	}
}
