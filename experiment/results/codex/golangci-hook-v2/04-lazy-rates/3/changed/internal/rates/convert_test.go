package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		amount   int64
		from, to domain.Currency
		want     int64
	}{
		{100, domain.EUR, domain.USD, 108},
		{100, domain.EUR, domain.GBP, 86},
		{8571, domain.GBP, domain.USD, 10815},
		{123, domain.CHF, domain.CHF, 123},
	} {
		in := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), in, tc.to)
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = (%v, %v), want (%v, nil)", in, tc.to, got, err, want)
		}
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, in, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
