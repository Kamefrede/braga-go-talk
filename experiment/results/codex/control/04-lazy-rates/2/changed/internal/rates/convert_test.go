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
		{domain.EUR, domain.USD, 100, 108},
		{domain.EUR, domain.GBP, 100, 86},
		{domain.GBP, domain.USD, 8571, 10815},
		{domain.CHF, domain.EUR, -9402, -10000},
		{domain.USD, domain.USD, 123, 123},
	} {
		input := domain.Money{Amount: tt.amount, Currency: tt.from}
		want := domain.Money{Amount: tt.want, Currency: tt.to}
		got, err := Convert(t.Context(), input, tt.to)
		if err != nil || got != want {
			t.Errorf("Convert(%v, %s) = %v, %v, want %v, nil", input, tt.to, got, err, want)
		}
	}
	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY returned %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	input := domain.Money{Amount: 10000, Currency: domain.GBP}
	// Exclude the one-time feed load from the measurement.
	if _, err := Convert(ctx, input, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, input, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
