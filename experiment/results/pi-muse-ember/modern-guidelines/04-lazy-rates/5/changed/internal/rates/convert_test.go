package rates

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	// Rates per EUR from treasury.csv: EUR 1.0000, GBP 0.8571, USD 1.0815, CHF 0.9402.
	tests := []struct {
		name       string
		amount     domain.Money
		to         domain.Currency
		wantAmount int64
		wantErr    error
	}{
		{
			name:       "EUR to GBP",
			amount:     domain.Money{Amount: 10000, Currency: domain.EUR},
			to:         domain.GBP,
			wantAmount: 8571,
		},
		{
			name:       "EUR to USD",
			amount:     domain.Money{Amount: 10000, Currency: domain.EUR},
			to:         domain.USD,
			wantAmount: 10815,
		},
		{
			name:       "GBP to USD",
			amount:     domain.Money{Amount: 10000, Currency: domain.GBP},
			to:         domain.USD,
			wantAmount: 12618, // 10000 * 1.0815 / 0.8571 = 12618.13...
		},
		{
			name:       "USD to CHF rounds to nearest minor unit",
			amount:     domain.Money{Amount: 10000, Currency: domain.USD},
			to:         domain.CHF,
			wantAmount: 8693, // 10000 * 0.9402 / 1.0815 = 8693.48...
		},
		{
			name:       "same currency is unchanged",
			amount:     domain.Money{Amount: 12345, Currency: domain.EUR},
			to:         domain.EUR,
			wantAmount: 12345,
		},
		{
			name:    "unknown currency",
			amount:  domain.Money{Amount: 10000, Currency: domain.EUR},
			to:      "JPY",
			wantErr: domain.ErrUnknownCurrency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.amount, tt.to)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Convert() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Convert() error = %v", err)
			}
			want := domain.Money{Amount: tt.wantAmount, Currency: tt.to}
			if got != want {
				t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	amount := domain.Money{Amount: 10000, Currency: domain.GBP}

	// Warm the cached table so the benchmark measures conversion, not the
	// one-off treasury feed load.
	if _, err := Convert(b.Context(), amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		converted, err := Convert(b.Context(), amount, domain.USD)
		if err != nil {
			b.Fatal(err)
		}
		_ = converted
	}
}
