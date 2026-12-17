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
		{domain.EUR, domain.USD, 100, 108},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.USD, domain.EUR, 100, 92},
		{domain.EUR, domain.CHF, 10, 9},
		{domain.EUR, domain.USD, 3000, 3245},
		{domain.CHF, domain.GBP, -1567, -1429},
		{domain.GBP, domain.GBP, math.MaxInt64, math.MaxInt64},
	} {
		in := domain.Money{Amount: tc.amount, Currency: tc.from}
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		got, err := Convert(t.Context(), in, tc.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", in, tc.to, got, err, want)
		}
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD); err == nil {
		t.Error("Convert succeeded for an overflowing result")
	}
	if _, err := Convert(t.Context(), domain.Money{Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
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
