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
		{domain.EUR, domain.USD, 10000, 10815},
		{domain.GBP, domain.USD, 100, 126},
		{domain.CHF, domain.EUR, 10, 11},
		{domain.USD, domain.USD, math.MaxInt64, math.MaxInt64},
	} {
		t.Run(string(tc.from)+"-to-"+string(tc.to), func(t *testing.T) {
			got, err := Convert(t.Context(), domain.Money{Amount: tc.amount, Currency: tc.from}, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tc.want, Currency: tc.to}); got != want {
				t.Errorf("Convert returned %v, want %v", got, want)
			}
		})
	}
}

func TestConvertErrors(t *testing.T) {
	amount := domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}
	if _, err := Convert(t.Context(), amount, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), amount, domain.USD); err == nil {
		t.Error("expected overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
