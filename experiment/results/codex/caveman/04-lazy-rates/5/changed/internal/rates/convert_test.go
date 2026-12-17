package rates

import (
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
		{domain.GBP, domain.USD, 10000, 12618},
		{domain.CHF, domain.CHF, 123, 123},
	} {
		input := domain.Money{Amount: tc.amount, Currency: tc.from}
		got, err := Convert(t.Context(), input, tc.to)
		if err != nil {
			t.Fatal(err)
		}
		want := domain.Money{Amount: tc.want, Currency: tc.to}
		if got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", input, tc.to, got, want)
		}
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
