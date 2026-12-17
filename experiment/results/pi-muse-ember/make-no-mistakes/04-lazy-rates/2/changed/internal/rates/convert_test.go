package rates

import (
	"context"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	// LoadTable is slow; the table is loaded once per process, so disable
	// the simulated feed delay before the first Convert call. Setting this
	// here (rather than relying on TestLoadTable) makes the test pass
	// regardless of test order.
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
			// 10000 * 1.0815 / 1.0000 = 10815
			want: domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "GBP to USD cross rate",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			// 10000 * 1.0815 / 0.8571 = 12618.13... -> 12618
			want: domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "EUR to GBP rounds to nearest minor unit",
			amount: domain.Money{Amount: 2500, Currency: domain.EUR},
			to:     domain.GBP,
			// 2500 * 0.8571 / 1.0000 = 2142.75 -> 2143
			want: domain.Money{Amount: 2143, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.USD,
			want:   domain.Money{Amount: 10000, Currency: domain.USD},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatalf("Convert(%v, %s) returned error: %v", tt.amount, tt.to, err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0

	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm up: trigger the one-time lazy load before timing so the slow
	// LoadTable is not charged to (the first) Convert iteration.
	var sink domain.Money
	warm, err := Convert(context.Background(), amount, domain.USD)
	if err != nil {
		b.Fatalf("warm-up Convert returned error: %v", err)
	}
	sink = warm

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := Convert(context.Background(), amount, domain.USD)
		if err != nil {
			b.Fatalf("Convert returned error: %v", err)
		}
		sink = got
	}
	_ = sink
}
