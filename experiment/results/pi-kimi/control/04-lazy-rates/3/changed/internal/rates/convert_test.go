package rates

import (
	"context"
	"testing"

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
			name:   "same currency",
			amount: domain.Money{Amount: 12345, Currency: domain.GBP},
			to:     domain.GBP,
			want:   domain.Money{Amount: 12345, Currency: domain.GBP},
		},
		{
			name:   "euros to US dollars",
			amount: domain.Money{Amount: 10000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 10815, Currency: domain.USD},
		},
		{
			name:   "pounds to US dollars rounds to nearest minor unit",
			amount: domain.Money{Amount: 100, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 126, Currency: domain.USD},
		},
		{
			name:   "US dollars to Swiss francs",
			amount: domain.Money{Amount: 100, Currency: domain.USD},
			to:     domain.CHF,
			want:   domain.Money{Amount: 87, Currency: domain.CHF},
		},
		{
			name:   "Swiss francs to euros",
			amount: domain.Money{Amount: 9402, Currency: domain.CHF},
			to:     domain.EUR,
			want:   domain.Money{Amount: 10000, Currency: domain.EUR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatalf("Convert() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Convert() = %v, want %v", got, tt.want)
			}
		})
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 100, Currency: domain.GBP}

	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
