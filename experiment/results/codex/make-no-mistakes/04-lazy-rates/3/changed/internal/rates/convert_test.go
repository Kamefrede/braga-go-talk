package rates

import (
	"errors"
	"grumblewick/internal/domain"
	"math"
	"testing"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		from, to     domain.Currency
		amount, want int64
	}{
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.GBP, domain.USD, 100, 126},
		{domain.CHF, domain.EUR, 9402, 10000},
		{domain.EUR, domain.GBP, -5000, -4286},
		{domain.USD, domain.USD, math.MaxInt64, math.MaxInt64},
	} {
		in := domain.Money{Currency: tc.from, Amount: tc.amount}
		got, err := Convert(t.Context(), in, tc.to)
		want := domain.Money{Currency: tc.to, Amount: tc.want}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v", in, tc.to, got, err, want)
		}
	}
	in := domain.Money{Currency: domain.EUR, Amount: math.MaxInt64}
	if _, err := Convert(t.Context(), in, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), in, domain.USD); err == nil {
		t.Error("expected overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	in := domain.Money{Currency: domain.GBP, Amount: 10000}
	// Exclude the one-time feed load.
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
