package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tt := range []struct {
		name        string
		input, want domain.Money
	}{
		{"round up", domain.Money{Amount: 100, Currency: domain.EUR}, domain.Money{Amount: 86, Currency: domain.GBP}},
		{"round down", domain.Money{Amount: 100, Currency: domain.EUR}, domain.Money{Amount: 108, Currency: domain.USD}},
		{"cross rate", domain.Money{Amount: -8571, Currency: domain.GBP}, domain.Money{Amount: -9402, Currency: domain.CHF}},
		{"same currency", domain.Money{Amount: 123, Currency: domain.USD}, domain.Money{Amount: 123, Currency: domain.USD}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.input, tt.want.Currency)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
	if _, err := Convert(t.Context(), domain.Money{Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("got %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
