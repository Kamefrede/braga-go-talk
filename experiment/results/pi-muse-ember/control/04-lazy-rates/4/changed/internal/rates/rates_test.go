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
	feedDelay = 0

	cases := []struct {
		name string
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{
			name: "EUR to USD",
			from: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:   domain.USD,
			want: domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name: "USD to GBP",
			from: domain.Money{Amount: 10000, Currency: domain.USD},
			to:   domain.GBP,
			want: domain.Money{Amount: 7925, Currency: domain.GBP},
		},
		{
			name: "GBP to CHF",
			from: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:   domain.CHF,
			want: domain.Money{Amount: 10970, Currency: domain.CHF},
		},
		{
			name: "EUR to GBP rounds to nearest minor unit",
			from: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:   domain.GBP,
			want: domain.Money{Amount: 10581, Currency: domain.GBP},
		},
		{
			name: "CHF to EUR",
			from: domain.Money{Amount: 9999, Currency: domain.CHF},
			to:   domain.EUR,
			want: domain.Money{Amount: 10635, Currency: domain.EUR},
		},
		{
			name: "same currency is unchanged",
			from: domain.Money{Amount: 100, Currency: domain.USD},
			to:   domain.USD,
			want: domain.Money{Amount: 100, Currency: domain.USD},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tc.from, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tc.from, tc.to, got, tc.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR -> JPY) error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.EUR}

	// Warm up: trigger the one-off lazy load of the rate table so its
	// cost is not attributed to the conversions being measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
