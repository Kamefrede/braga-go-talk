package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tt := range []struct {
		from, to     domain.Currency
		amount, want int64
	}{
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.CHF, domain.EUR, 100, 106},
		{domain.USD, domain.USD, 123, 123},
	} {
		in := domain.Money{Amount: tt.amount, Currency: tt.from}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		got, err := Convert(t.Context(), in, tt.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", in, tt.to, got, err, want)
		}
	}
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Warm the cache before timing conversions.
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
