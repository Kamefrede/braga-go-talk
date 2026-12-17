package rates

import (
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tt := range []struct {
		from, to     domain.Currency
		amount, want int64
	}{
		{domain.EUR, domain.USD, 100, 108},
		{domain.GBP, domain.USD, 100, 126},
		{domain.CHF, domain.EUR, 100, 106},
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.EUR, domain.USD, -1000, -1082},
		{domain.GBP, domain.GBP, math.MaxInt64, math.MaxInt64},
	} {
		in := domain.Money{Amount: tt.amount, Currency: tt.from}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		got, err := Convert(t.Context(), in, tt.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v", in, tt.to, got, err, want)
		}
	}
	in := domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}
	if _, err := Convert(t.Context(), in, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), in, domain.USD); !errors.Is(err, errOverflow) {
		t.Errorf("overflow error = %v", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, in, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Convert(ctx, in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
