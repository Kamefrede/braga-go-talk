package rates

import (
	"errors"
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
		{name: "same currency", amount: domain.Money{Amount: 12345, Currency: domain.EUR}, to: domain.EUR, want: domain.Money{Amount: 12345, Currency: domain.EUR}},
		{name: "eur to usd", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: domain.USD, want: domain.Money{Amount: 10815, Currency: domain.USD}},
		{name: "eur to chf", amount: domain.Money{Amount: 10000, Currency: domain.EUR}, to: domain.CHF, want: domain.Money{Amount: 9402, Currency: domain.CHF}},
		{name: "gbp to usd", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.USD, want: domain.Money{Amount: 12618, Currency: domain.USD}},
		{name: "gbp to eur rounds down", amount: domain.Money{Amount: 10000, Currency: domain.GBP}, to: domain.EUR, want: domain.Money{Amount: 11667, Currency: domain.EUR}},
		{name: "usd to gbp small amount", amount: domain.Money{Amount: 100, Currency: domain.USD}, to: domain.GBP, want: domain.Money{Amount: 79, Currency: domain.GBP}},
		{name: "chf to gbp rounds up", amount: domain.Money{Amount: 999, Currency: domain.CHF}, to: domain.GBP, want: domain.Money{Amount: 911, Currency: domain.GBP}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0

	_, err := Convert(t.Context(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(EUR, JPY) error = %v, want ErrUnknownCurrency", err)
	}

	_, err = Convert(t.Context(), domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD)
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert(JPY, USD) error = %v, want ErrUnknownCurrency", err)
	}
}

var benchmarkConvertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up so the one-off lazy load is not attributed to the loop.
	converted, err := Convert(b.Context(), amount, domain.USD)
	if err != nil {
		b.Fatal(err)
	}
	benchmarkConvertSink = converted

	for b.Loop() {
		converted, err := Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkConvertSink = converted
	}
}
