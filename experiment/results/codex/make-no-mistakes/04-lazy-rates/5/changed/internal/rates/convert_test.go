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
		{domain.EUR, domain.GBP, 100, 86},
		{domain.CHF, domain.EUR, 100, 106},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.EUR, domain.USD, -1000, -1082},
		{domain.USD, domain.USD, math.MaxInt64, math.MaxInt64},
	} {
		input := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), input, tc.to)
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", input, tc.to, got, err, want)
		}
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency: got %v", err)
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD); err == nil {
		t.Error("expected overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 10000, Currency: domain.GBP}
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
