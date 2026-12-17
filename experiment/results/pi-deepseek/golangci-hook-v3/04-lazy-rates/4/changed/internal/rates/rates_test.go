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
		name string
		from domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{
			name: "EUR to USD",
			from: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:   domain.USD,
			want: domain.Money{Amount: 13351, Currency: domain.USD},
		},
		{
			name: "GBP to USD",
			from: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:   domain.USD,
			want: domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name: "USD to EUR",
			from: domain.Money{Amount: 10000, Currency: domain.USD},
			to:   domain.EUR,
			want: domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name: "CHF to GBP",
			from: domain.Money{Amount: 5000, Currency: domain.CHF},
			to:   domain.GBP,
			want: domain.Money{Amount: 4558, Currency: domain.GBP},
		},
		{
			name: "same currency",
			from: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:   domain.EUR,
			want: domain.Money{Amount: 12345, Currency: domain.EUR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR); err == nil {
		t.Error("Convert(JPY, EUR) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
