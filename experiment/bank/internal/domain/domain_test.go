package domain

import (
	"testing"
	"time"
)

func TestStandardFee(t *testing.T) {
	tests := []struct {
		name   string
		amount int64
		want   int64
	}{
		{"small transfers pay the minimum", 1000, 25},
		{"half a percent in between", 100_000, 500},
		{"large transfers are capped", 10_000_000, 2500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StandardFee(Money{Amount: tt.amount, Currency: EUR})
			if got.Amount != tt.want || got.Currency != EUR {
				t.Errorf("StandardFee(%d) = %v, want %d EUR", tt.amount, got, tt.want)
			}
		})
	}
}

func TestNextBusinessDay(t *testing.T) {
	tests := []struct {
		from string
		want string
	}{
		{"2026-12-16T15:04:05Z", "2026-12-17"}, // Wednesday
		{"2026-12-18T09:00:00Z", "2026-12-21"}, // Friday
		{"2026-12-19T23:59:00Z", "2026-12-21"}, // Saturday
	}
	for _, tt := range tests {
		from, err := time.Parse(time.RFC3339, tt.from)
		if err != nil {
			t.Fatal(err)
		}
		if got := NextBusinessDay(from).Format(time.DateOnly); got != tt.want {
			t.Errorf("NextBusinessDay(%s) = %s, want %s", tt.from, got, tt.want)
		}
	}
}

func TestParseCurrency(t *testing.T) {
	if c, err := ParseCurrency(" eur "); err != nil || c != EUR {
		t.Errorf("ParseCurrency(eur) = %q, %v", c, err)
	}
	if _, err := ParseCurrency("DOGE"); err == nil {
		t.Error("ParseCurrency(DOGE) succeeded, want an error")
	}
}
