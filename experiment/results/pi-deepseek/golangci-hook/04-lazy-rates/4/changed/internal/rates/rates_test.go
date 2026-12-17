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
			name:   "USD to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11667, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 50, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 43, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 1234, Currency: domain.EUR},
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

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 12345, Currency: domain.GBP}
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
