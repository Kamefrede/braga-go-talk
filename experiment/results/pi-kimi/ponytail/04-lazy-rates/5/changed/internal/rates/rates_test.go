package rates

import (
	"context"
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
		want   domain.Money
	}{
		{name: "euros to dollars", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: domain.USD, want: domain.Money{Amount: 10815, Currency: domain.USD}},
		{name: "pounds to dollars", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.USD, want: domain.Money{Amount: 12618, Currency: domain.USD}},
		{name: "dollars to euros", amount: domain.Money{Amount: 10000, Currency: domain.USD}, to: domain.EUR, want: domain.Money{Amount: 9246, Currency: domain.EUR}},
		{name: "rounds to nearest minor unit", amount: domain.Money{Amount: 1, Currency: domain.USD}, to: domain.GBP, want: domain.Money{Amount: 1, Currency: domain.GBP}},
		{name: "same currency", amount: domain.Money{Amount: 1234, Currency: domain.CHF}, to: domain.CHF, want: domain.Money{Amount: 1234, Currency: domain.CHF}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.EUR}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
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
