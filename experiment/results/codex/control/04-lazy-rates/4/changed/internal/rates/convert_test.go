package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct{ input, want domain.Money }{
		{domain.Money{Amount: 100, Currency: domain.EUR}, domain.Money{Amount: 108, Currency: domain.USD}},
		{domain.Money{Amount: 100, Currency: domain.EUR}, domain.Money{Amount: 86, Currency: domain.GBP}},
		{domain.Money{Amount: 8571, Currency: domain.GBP}, domain.Money{Amount: 10815, Currency: domain.USD}},
		{domain.Money{Amount: 42, Currency: domain.CHF}, domain.Money{Amount: 42, Currency: domain.CHF}},
	} {
		got, err := Convert(t.Context(), tc.input, tc.want.Currency)
		if err != nil || got != tc.want {
			t.Errorf("Convert(%v, %s) = (%v, %v), want (%v, nil)", tc.input, tc.want.Currency, got, err, tc.want)
		}
	}
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 100, Currency: domain.GBP}
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
