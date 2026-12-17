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

	tests := []struct {
		name string
		in   domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{"USD to EUR", domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}},
		{"EUR to CHF", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{"same currency", domain.Money{Amount: 1234, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 1234, Currency: domain.EUR}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.in, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.in, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: "JPY"}, domain.EUR); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(context.Background(), in, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(context.Background(), in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
