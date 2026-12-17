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
		{domain.EUR, domain.GBP, 1000, 857},
		{domain.GBP, domain.USD, 10000, 12618},
		{domain.CHF, domain.CHF, 123, 123},
	} {
		t.Run(string(tt.from)+" to "+string(tt.to), func(t *testing.T) {
			in := domain.Money{Amount: tt.amount, Currency: tt.from}
			got, err := Convert(t.Context(), in, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
				t.Errorf("Convert(%v, %s) = %v, want %v", in, tt.to, got, want)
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
