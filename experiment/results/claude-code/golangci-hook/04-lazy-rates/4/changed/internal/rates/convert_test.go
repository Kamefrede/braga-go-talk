package rates

import (
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"

	"grumblewick/internal/domain"
)

func TestMain(m *testing.M) {
	// Skip the simulated file-share delay before anything triggers the load.
	feedDelay = 0
	os.Exit(m.Run())
}

func TestConvert(t *testing.T) {
	tests := []struct {
		name string
		in   domain.Money
		to   domain.Currency
		want domain.Money
	}{
		{"EUR to USD", domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		{"USD to EUR rounds", domain.Money{Amount: 10000, Currency: domain.USD}, domain.EUR, domain.Money{Amount: 9246, Currency: domain.EUR}}, // 9246.42
		{"GBP to USD", domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, domain.Money{Amount: 12618, Currency: domain.USD}},       // 12618.13
		{"CHF to GBP rounds up", domain.Money{Amount: 1, Currency: domain.CHF}, domain.GBP, domain.Money{Amount: 1, Currency: domain.GBP}},     // 0.9116
		{"same currency", domain.Money{Amount: 4242, Currency: domain.GBP}, domain.GBP, domain.Money{Amount: 4242, Currency: domain.GBP}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Convert(t.Context(), tt.in, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Convert(%v, %s) = %v, want %v", tt.in, tt.to, got, tt.want)
			}
		})
	}
}

func TestConvertUnknownCurrency(t *testing.T) {
	_, err := Convert(t.Context(), domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want %v", err, domain.ErrUnknownCurrency)
	}
}

func TestTreasuryTableShared(t *testing.T) {
	const callers = 16
	tables := make([]Table, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			table, err := treasuryTable()
			if err != nil {
				t.Error(err)
			}
			tables[i] = table
		})
	}
	wg.Wait()
	for i, table := range tables {
		// Every caller must share the one loaded map, not a fresh load.
		if reflect.ValueOf(table.perEUR).UnsafePointer() != reflect.ValueOf(tables[0].perEUR).UnsafePointer() {
			t.Errorf("caller %d got a different table than caller 0", i)
		}
	}
}

func BenchmarkConvert(b *testing.B) {
	ctx := b.Context()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil { // load outside the timed loop
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
