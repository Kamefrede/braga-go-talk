package rates

import (
	"errors"
	"math"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tc := range []struct {
		amount   int64
		from, to domain.Currency
		want     int64
	}{
		{100, domain.EUR, domain.GBP, 86},
		{100, domain.GBP, domain.USD, 126},
		{9402, domain.CHF, domain.EUR, 10000},
		{-1000, domain.EUR, domain.USD, -1082},
		{math.MaxInt64, domain.USD, domain.USD, math.MaxInt64},
	} {
		input := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), input, tc.to)
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", input, tc.to, got, err, want)
		}
	}
	eur := domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}
	if _, err := Convert(t.Context(), eur, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), eur, domain.USD); err == nil {
		t.Error("expected overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Exclude the one-time treasury feed load.
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
