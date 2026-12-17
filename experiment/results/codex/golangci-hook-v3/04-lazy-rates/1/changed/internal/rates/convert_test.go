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
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.CHF, domain.EUR, 100, 106},
		{domain.EUR, domain.USD, -1000, -1082},
		{domain.GBP, domain.GBP, 123, 123},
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
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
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
