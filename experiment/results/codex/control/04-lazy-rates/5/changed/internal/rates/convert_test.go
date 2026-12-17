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
		{domain.EUR, domain.GBP, 100, 86},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.CHF, domain.CHF, 123, 123},
	} {
		input := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), input, tc.to)
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", input, tc.to, got, err, want)
		}
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Fatalf("got %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Warm the cache before timing conversions.
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}

func TestConvertOverflow(t *testing.T) {
	input := domain.Money{Amount: 1<<63 - 1, Currency: domain.EUR}
	if _, err := Convert(t.Context(), input, domain.USD); err == nil {
		t.Fatal("expected an overflow error")
	}
}
