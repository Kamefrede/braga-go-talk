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
		{domain.GBP, domain.USD, 100, 126},
		{domain.CHF, domain.EUR, 9402, 10000},
		{domain.USD, domain.USD, math.MaxInt64, math.MaxInt64},
	} {
		input := domain.Money{Currency: tc.from, Amount: tc.amount}
		got, err := Convert(t.Context(), input, tc.to)
		want := domain.Money{Currency: tc.to, Amount: tc.want}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v", input, tc.to, got, err, want)
		}
	}
	if _, err := Convert(t.Context(), domain.Money{Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
	}
	if _, err := Convert(t.Context(), domain.Money{Currency: domain.EUR, Amount: math.MaxInt64}, domain.USD); err == nil {
		t.Error("expected overflow error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Currency: domain.GBP, Amount: 10000}
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
