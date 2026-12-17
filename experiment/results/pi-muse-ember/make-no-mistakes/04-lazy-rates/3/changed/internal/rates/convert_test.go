package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "CHF to GBP rounds to nearest",
			amount: domain.Money{Amount: 12345, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 11254, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 1234, Currency: domain.GBP},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	feedDelay = 0

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert(EUR -> JPY) succeeded, want an error")
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Prime the once-only load so the one-time cost of LoadTable is not
	// attributed to (or repeated across) the measured iterations.
	if _, err := Convert(context.Background(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		converted, err := Convert(context.Background(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = converted
	}
}
