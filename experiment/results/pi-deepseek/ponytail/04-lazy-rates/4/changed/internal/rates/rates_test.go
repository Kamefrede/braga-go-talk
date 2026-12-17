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
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{"EUR to GBP", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.GBP, 8571},
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815},
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618},
		{"CHF to EUR", domain.Money{Amount: 10000, Currency: domain.CHF}, domain.EUR, 10636},
		{"EUR to EUR", domain.Money{Amount: 12345, Currency: domain.EUR}, domain.EUR, 12345},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got.Currency != tt.to || got.Amount != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %d %s", tt.from, tt.to, got, tt.want, tt.to)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(context.Background(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(context.Background(), amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
