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
		want   int64
	}{
		{"euro to dollars", domain.Money{Amount: 10_000, Currency: domain.EUR}, domain.USD, 10_815},
		{"pounds to euro", domain.Money{Amount: 10_000, Currency: domain.GBP}, domain.EUR, 11_667},
		{"dollars to swiss francs", domain.Money{Amount: 10_000, Currency: domain.USD}, domain.CHF, 8_693},
		{"swiss francs to pounds", domain.Money{Amount: 12_345, Currency: domain.CHF}, domain.GBP, 11_254},
		{"same currency", domain.Money{Amount: 12_345, Currency: domain.EUR}, domain.EUR, 12_345},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Amount != tt.want || got.Currency != tt.to {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.amount, tt.to, got, tt.want, tt.to)
			}
		})
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, domain.Currency("JPY")); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	if _, err := loadTable(); err != nil {
		b.Fatal(err)
	}

	ctx := b.Context()
	amount := domain.Money{Amount: 10_000, Currency: domain.EUR}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
