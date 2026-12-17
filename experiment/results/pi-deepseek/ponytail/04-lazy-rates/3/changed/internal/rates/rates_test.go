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
	ctx := context.Background()

	tests := []struct {
		name    string
		amount  domain.Money
		to      domain.Currency
		want    int64
		wantErr error
	}{
		{name: "eur to usd", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: domain.USD, want: 10815},
		{name: "gbp to chf rounds", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.CHF, want: 10970},
		{name: "chf to usd rounds", amount: domain.Money{Amount: 10000, Currency: domain.CHF}, to: domain.USD, want: 11503},
		{name: "chf to eur rounds down", amount: domain.Money{Amount: 100, Currency: domain.CHF}, to: domain.EUR, want: 106},
		{name: "same currency", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.GBP, want: 10000},
		{name: "unknown from", amount: domain.Money{Amount: 10000, Currency: "JPY"}, to: domain.USD, wantErr: domain.ErrUnknownCurrency},
		{name: "unknown to", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: "JPY", wantErr: domain.ErrUnknownCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.amount, tt.to)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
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

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
