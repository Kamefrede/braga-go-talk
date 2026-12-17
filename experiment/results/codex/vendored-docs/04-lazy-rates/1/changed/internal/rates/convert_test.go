package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		amount domain.Money
		want   domain.Money
	}{
		{domain.Money{Amount: 1000, Currency: domain.EUR}, domain.Money{Amount: 1082, Currency: domain.USD}},
		{domain.Money{Amount: 100, Currency: domain.USD}, domain.Money{Amount: 92, Currency: domain.EUR}},
		{domain.Money{Amount: 8571, Currency: domain.GBP}, domain.Money{Amount: 9402, Currency: domain.CHF}},
		{domain.Money{Amount: 123, Currency: domain.GBP}, domain.Money{Amount: 123, Currency: domain.GBP}},
	} {
		got, err := Convert(t.Context(), tc.amount, tc.want.Currency)
		if err != nil || got != tc.want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", tc.amount, tc.want.Currency, got, err, tc.want)
		}
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Exclude the first feed fetch from the timed loop.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
