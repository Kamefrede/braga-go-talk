package rates

import (
	"log/slog"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func resetTableCache() {
	loadCachedTable = sync.OnceValues(loadTableWithLogging)
}

func TestConvert(t *testing.T) {
	previousDelay := feedDelay
	feedDelay = 0
	resetTableCache()
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		slog.SetDefault(previousLogger)
		feedDelay = previousDelay
		resetTableCache()
	})

	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "USD to EUR",
			amount: domain.Money{Amount: 10000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 9246, Currency: domain.EUR},
		},
		{
			name:   "EUR to GBP",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.GBP,
			want:   domain.Money{Amount: 8571, Currency: domain.GBP},
		},
		{
			name:   "GBP to USD",
			amount: domain.Money{Amount: 10000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 12618, Currency: domain.USD},
		},
		{
			name:   "rounds to nearest minor unit",
			amount: domain.Money{Amount: 12345, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 9784, Currency: domain.GBP},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.amount, tt.to, got, tt.want)
			}
		})
	}

	if _, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert to unknown currency succeeded, want an error")
	}
}

var benchmarkConverted domain.Money

func BenchmarkConvert(b *testing.B) {
	previousDelay := feedDelay
	feedDelay = 0
	resetTableCache()
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() {
		slog.SetDefault(previousLogger)
		feedDelay = previousDelay
		resetTableCache()
	})

	amount := domain.Money{Amount: 10000, Currency: domain.USD}
	if _, err := Convert(b.Context(), amount, domain.EUR); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		got, err := Convert(b.Context(), amount, domain.EUR)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkConverted = got
	}
}
