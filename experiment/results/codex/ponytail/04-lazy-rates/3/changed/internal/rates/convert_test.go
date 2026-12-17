package rates

import (
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		from, to     domain.Currency
		amount, want int64
	}{
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.CHF, domain.EUR, 100, 106},
		{domain.USD, domain.USD, math.MaxInt64, math.MaxInt64},
	} {
		in := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), in, tc.to)
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v; want %v, nil", in, tc.to, got, err, want)
		}
	}
	in := domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}
	if _, err := Convert(t.Context(), in, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), in, domain.USD); err == nil {
		t.Error("expected overflow error")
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
