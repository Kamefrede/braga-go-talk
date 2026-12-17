package rates

import (
	"context"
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
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10815, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "CHF to EUR rounds to nearest minor unit",
			amount: domain.Money{Amount: 10000, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10636, Currency: domain.EUR},
		},
		{
			name:   "USD to CHF rounds up",
			amount: domain.Money{Amount: 5000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 4347, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Convert(context.Background(), test.amount, test.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("Convert(%s, %s) = %s, want %s", test.amount, test.to, got, test.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR, JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Warm up so the one-time treasury load is not attributed to the
	// conversions being measured.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	var converted domain.Money
	for b.Loop() {
		var err error
		converted, err = Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = converted
}
