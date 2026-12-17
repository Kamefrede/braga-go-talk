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
			name:   "euros to dollars",
			amount: domain.Money{Amount: 1000, Currency: domain.EUR},
			to:     domain.USD,
			want:   domain.Money{Amount: 1082, Currency: domain.USD},
		},
		{
			name:   "pounds to dollars",
			amount: domain.Money{Amount: 1000, Currency: domain.GBP},
			to:     domain.USD,
			want:   domain.Money{Amount: 1262, Currency: domain.USD},
		},
		{
			name:   "dollars to pounds",
			amount: domain.Money{Amount: 1000, Currency: domain.USD},
			to:     domain.GBP,
			want:   domain.Money{Amount: 793, Currency: domain.GBP},
		},
		{
			name:   "same currency",
			amount: domain.Money{Amount: 1234, Currency: domain.CHF},
			to:     domain.CHF,
			want:   domain.Money{Amount: 1234, Currency: domain.CHF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(context.Background(), tt.amount, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert() = %v, want %v", got, tt.want)
			}
		})
	}

	if _, err := Convert(context.Background(), domain.Money{Amount: 1000, Currency: domain.EUR}, "JPY"); err == nil {
		t.Error("Convert() with an unknown currency succeeded, want an error")
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := context.Background()
	amount := domain.Money{Amount: 1000, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
