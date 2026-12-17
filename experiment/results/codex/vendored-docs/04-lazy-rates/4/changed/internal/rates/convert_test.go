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
		{domain.EUR, domain.USD, 100, 108},
		{domain.EUR, domain.USD, 1000, 1082},
		{domain.GBP, domain.CHF, 8571, 9402},
		{domain.USD, domain.EUR, 10815, 10000},
		{domain.CHF, domain.CHF, 123, 123},
	} {
		t.Run(string(tc.from)+"-"+string(tc.to), func(t *testing.T) {
			input := domain.Money{Amount: tc.amount, Currency: tc.from}
			got, err := Convert(t.Context(), input, tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tc.want, Currency: tc.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", input, tc.to, got, want)
			}
		})
	}
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown currency: got %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
