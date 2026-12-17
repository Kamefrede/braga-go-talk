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
		{domain.GBP, domain.USD, 100, 126},
		{domain.CHF, domain.EUR, 1000, 1064},
		{domain.USD, domain.USD, 123, 123},
	} {
		in := domain.Money{Amount: tc.amount, Currency: tc.from}
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		got, err := Convert(t.Context(), in, tc.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v", in, tc.to, got, err, want)
		}
	}

	if _, err := Convert(t.Context(), domain.Money{Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency error = %v", err)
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
