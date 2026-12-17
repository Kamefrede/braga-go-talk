package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		from, to     domain.Currency
		amount, want int64
	}{
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.EUR, domain.USD, 3000, 3245},
		{domain.EUR, domain.USD, -3000, -3245},
		{domain.EUR, domain.CHF, 100, 94},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.USD, domain.EUR, 10815, 10000},
		{domain.GBP, domain.GBP, 123, 123},
	} {
		in := domain.Money{Amount: tc.amount, Currency: tc.from}
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		got, err := Convert(t.Context(), in, tc.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", in, tc.to, got, err, want)
		}
	}

	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Warm the cache before timing steady-state conversions.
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
