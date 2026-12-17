package rates

import (
	"context"
	"errors"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name   string
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		{
			name:   "euros to dollars rounds half up",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 1082, Currency: domain.USD},
		},
		{
			name:   "dollars to euros",
			amount: domain.Money{Amount: 1000, Currency: domain.USD},
			to:     domain.EUR,
			want:   domain.Money{Amount: 925, Currency: domain.EUR},
		},
		{
			name:   "pounds to dollars uses a cross rate",
			amount: domain.Money{Amount: 1000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 1262, Currency: domain.USD},
		},
		{
			name:   "francs to pounds",
			amount: domain.Money{Amount: 1000, Currency: domain.CHF},
			to:     domain.GBP,
			want:   domain.Money{Amount: 912, Currency: domain.GBP},
		},
		{
			name:   "same currency is unchanged",
			amount: domain.Money{Amount: 12345, Currency: domain.EUR},
			to:     domain.EUR,
			want:   domain.Money{Amount: 12345, Currency: domain.EUR},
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

func TestTableCache(t *testing.T) {
	t.Run("returns the same table", func(t *testing.T) {
		published := time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC)
		want := Table{Published: published, perEUR: map[domain.Currency]float64{domain.EUR: 1}}
		calls := 0
		cache := tableCache{load: func() (Table, error) {
			calls++
			return want, nil
		}}

		for range 2 {
			got, err := cache.get(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !got.Published.Equal(want.Published) || got.perEUR[domain.EUR] != 1 {
				t.Errorf("cached table = %+v, want %+v", got, want)
			}
		}
		if calls != 1 {
			t.Errorf("LoadTable called %d times, want 1", calls)
		}
	})

	t.Run("returns the same loading error", func(t *testing.T) {
		wantErr := errors.New("treasury unavailable")
		calls := 0
		cache := tableCache{load: func() (Table, error) {
			calls++
			return Table{}, wantErr
		}}

		for range 2 {
			_, err := cache.get(context.Background())
			if err != wantErr {
				t.Errorf("cached error = %v, want %v", err, wantErr)
			}
		}
		if calls != 1 {
			t.Errorf("LoadTable called %d times, want 1", calls)
		}
	})
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 1000, Currency: domain.EUR}

	// Pay the one-time table loading cost before measuring conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()

	var converted domain.Money
	var err error
	for b.Loop() {
		converted, err = Convert(ctx, amount, domain.USD)
	}
	if err != nil {
		b.Fatal(err)
	}
	if want := (domain.Money{Amount: 1082, Currency: domain.USD}); converted != want {
		b.Fatalf("Convert() = %v, want %v", converted, want)
	}
}
