package rates

import (
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   int64
	}{
		{"same currency", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.EUR, 12345},
		{"pounds to dollars", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		{"dollars to pounds", domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, 7925},
		{"euros to francs", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.CHF, 11607},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.Money{Amount: tt.want, Currency: tt.to}
			if got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, want)
			}
		})
	}
}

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

var benchmarkConversion domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Load the table before measuring so the benchmark covers conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		converted, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkConversion = converted
	}
}
