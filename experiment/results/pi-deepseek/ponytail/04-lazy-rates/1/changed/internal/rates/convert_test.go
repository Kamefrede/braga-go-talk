package rates

import (
	"context"
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		name string
		in   domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{
			name: "eur to usd",
			in:   domain.Money{Amount: 10000, Currency: domain.EUR},
			to:   domain.USD,
			want: domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name: "usd to eur",
			in:   domain.Money{Amount: 10815, Currency: domain.USD},
			to:   domain.EUR,
			want: domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name: "gbp to usd rounds to nearest minor unit",
			in:   domain.Money{Amount: 10000, Currency: domain.GBP},
			to:   domain.USD,
			want: domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name: "same currency",
			in:   domain.Money{Amount: 1234, Currency: domain.CHF},
			to:   domain.CHF,
			want: domain.Money{Amount: 1234, Currency: domain.CHF},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(ctx, tt.in, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.in, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	in := domain.Money{Amount: 10000, Currency: domain.GBP}
	if _, err := Convert(ctx, in, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, in, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
