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
			name:   "EUR to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10815, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "USD to CHF",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 8693, Currency: domain.CHF},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 100, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 86, Currency: domain.GBP},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
	if _, err := Convert(context.Background(), domain.Money{Amount: 10000, Currency: "JPY"}, domain.USD); err == nil {
		t.Error("Convert from unknown currency succeeded, want an error")
	}
}

var convertSink domain.Money

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up: trigger the one-time table load so the benchmark measures
	// conversion using the cached table, not the slow first load.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		got, err := Convert(ctx, amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		convertSink = got
	}
}
