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
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{"USD to GBP", domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, domain.Money{Amount: 7925, Currency: domain.GBP}},
		{"GBP to EUR", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.EUR, domain.Money{Amount: 11667, Currency: domain.EUR}},
		{"EUR to CHF", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{"CHF to USD", domain.Money{Amount: 5000, Currency: domain.CHF}, domain.USD, domain.Money{Amount: 5751, Currency: domain.USD}},
		{"same currency", domain.Money{Amount: 12345, Currency: domain.GBP}, domain.GBP, domain.Money{Amount: 12345, Currency: domain.GBP}},
		{"rounds to nearest minor unit", domain.Money{Amount: 999, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 856, Currency: domain.GBP}},
		{"single cent", domain.Money{Amount: 1, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 1, Currency: domain.USD}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %+v, want %+v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}
	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(JPY, USD) error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up so the one-off lazy load is not attributed to every iteration.
	if _, err := Convert(context.Background(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(context.Background(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		if got.Amount != 12618 {
			b.Fatalf("Convert(%v, USD) = %+v", amount, got)
		}
	}
}
