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
	ctx := t.Context()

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
			name:   "USD to GBP rounds to nearest minor unit",
			amount: domain.Money{Amount: 10_000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 7_925, Currency: domain.GBP},
		},
		{
			name:   "GBP to EUR",
			amount: domain.Money{Amount: 10_000, Currency: domain.GBP},
			to:     domain.EUR,
			want:   domain.Money{Amount: 11_667, Currency: domain.EUR},
		},
		{
			name:   "EUR to CHF",
			amount: domain.Money{Amount: 10_000, Currency: domain.EUR},
			to:     domain.CHF,
			want:   domain.Money{Amount: 9_402, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 2_500, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 2_500, Currency: domain.CHF},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 12_345, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 10_732, Currency: domain.CHF},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(ctx, tc.amount, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.amount, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: "JPY"}, domain.USD); err == nil {
		t.Error("Convert(JPY, USD) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 12_345, Currency: domain.USD}

	var converted domain.Money
	for b.Loop() {
		var err error
		converted, err = Convert(ctx, amount, domain.CHF)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = converted
}
