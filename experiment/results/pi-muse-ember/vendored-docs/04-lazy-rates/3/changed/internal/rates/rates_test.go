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
		name    string
		amount  domain.Money
		to      domain.Currency
		want    domain.Money
		wantErr error
	}{
		{
			name:   "eur to usd",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "gbp to usd via eur",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "usd to eur",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "usd to chf rounds up",
			amount: domain.Money{Amount: 9999, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 12345, Currency: domain.CHF},
		},
		{
			name:   "half rounds up",
			amount: domain.Money{Amount: 5000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 4286, Currency: domain.GBP},
		},
		{
			name:    "unknown currency",
			amount:  domain.Money{Amount: 10000, Currency: domain.EUR},
			to:      "JPY",
			wantErr: domain.ErrUnknownCurrency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Convert(%v, %s) error = %v, want %v", tt.amount, tt.to, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Convert(%v, %s): %v", tt.amount, tt.to, err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up: trigger the one-time load of the treasury table so the
	// benchmark measures conversions, not loading.
	converted, err := Convert(b.Context(), amount, domain.USD)
	if err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err = Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = converted
}
