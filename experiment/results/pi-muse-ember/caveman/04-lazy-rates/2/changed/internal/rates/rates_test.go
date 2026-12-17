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
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}},
		{domain.Money{Amount: 2500, Currency: domain.CHF}, domain.GBP, domain.Money{Amount: 2279, Currency: domain.GBP}},
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.EUR, domain.Money{Amount: 10000, Currency: domain.EUR}},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.amount, tt.to)
		if err != nil {
			t.Fatalf("Convert(%v, %s): %v", tt.amount, tt.to, err)
		}
		if got != tt.want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
		}
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR -> JPY) succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm the cache so the one-time table load is not measured.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
