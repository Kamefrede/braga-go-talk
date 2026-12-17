package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	for _, tt := range []struct {
		amount   int64
		from, to domain.Currency
		want     int64
	}{
		{1000, domain.EUR, domain.USD, 1082},
		{1000, domain.EUR, domain.CHF, 940},
		{8571, domain.GBP, domain.USD, 10815},
		{123, domain.GBP, domain.GBP, 123},
	} {
		t.Run(string(tt.from)+"-"+string(tt.to), func(t *testing.T) {
			input := domain.Money{Amount: tt.amount, Currency: tt.from}
			got, err := Convert(t.Context(), input, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", input, tt.to, got, want)
			}
		})
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
