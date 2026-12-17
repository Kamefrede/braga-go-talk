package rates

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0

	tests := []struct {
		from domain.Money
		to   domain.Currency
		want int64
	}{
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, 10815}, // 100 × 1.0815
		{domain.Money{Amount: 10000, Currency: domain.GBP}, domain.USD, 12618}, // 12618.13 rounds down
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, 7925},  // 7925.10 rounds down
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.CHF, 9402},
		{domain.Money{Amount: 10000, Currency: domain.CHF}, domain.EUR, 10636}, // 10636.03
		{domain.Money{Amount: 999, Currency: domain.EUR}, domain.GBP, 856},     // 856.24
		{domain.Money{Amount: 5, Currency: domain.GBP}, domain.EUR, 6},         // 5.83 rounds up
		{domain.Money{Amount: 12345, Currency: domain.GBP}, domain.GBP, 12345},
	}
	for _, tt := range tests {
		got, err := Convert(context.Background(), tt.from, tt.to)
		if err != nil {
			t.Errorf("Convert(%v, %s) error: %v", tt.from, tt.to, err)
			continue
		}
		if want := (domain.Money{Amount: tt.want, Currency: tt.to}); got != want {
			t.Errorf("Convert(%v, %s) = %v, want %v", tt.from, tt.to, got, want)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	_, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY")
	if !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY error = %v, want ErrUnknownCurrency", err)
	}

	if _, err := Convert(ctx, domain.Money{Amount: math.MaxInt64, Currency: domain.EUR}, domain.USD); err == nil {
		t.Error("Convert of MaxInt64 EUR to USD succeeded, want an overflow error")
	}
}

func TestLazyTableLoadsOnceAndSharesResult(t *testing.T) {
	for _, loadErr := range []error{nil, errors.New("file share is down")} {
		var loads atomic.Int32
		release := make(chan struct{})
		lt := newLazyTable(func() (Table, error) {
			loads.Add(1)
			<-release
			if loadErr != nil {
				return Table{}, loadErr
			}
			return Table{Published: time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)}, nil
		})

		const callers = 20
		var wg sync.WaitGroup
		tables := make([]Table, callers)
		errs := make([]error, callers)
		for i := range callers {
			wg.Go(func() { tables[i], errs[i] = lt.get(context.Background()) })
		}
		close(release)
		wg.Wait()

		if n := loads.Load(); n != 1 {
			t.Errorf("loadErr=%v: loaded %d times, want 1", loadErr, n)
		}
		for i := range callers {
			if errs[i] != loadErr {
				t.Errorf("loadErr=%v: caller %d got error %v", loadErr, i, errs[i])
			}
			if loadErr == nil && tables[i].Published != tables[0].Published {
				t.Errorf("caller %d got a different table", i)
			}
		}
		if _, err := lt.get(context.Background()); err != loadErr || loads.Load() != 1 {
			t.Errorf("loadErr=%v: later call got %v after %d loads", loadErr, err, loads.Load())
		}
	}
}

func TestLazyTableCancelledCallerDoesNotAbortLoad(t *testing.T) {
	release := make(chan struct{})
	lt := newLazyTable(func() (Table, error) {
		<-release
		return Table{perEUR: map[domain.Currency]float64{domain.EUR: 1}}, nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lt.get(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("get with cancelled ctx error = %v, want context.Canceled", err)
	}

	close(release)
	table, err := lt.get(context.Background())
	if err != nil || len(table.perEUR) != 1 {
		t.Errorf("get after cancelled caller = %+v, %v", table, err)
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	// Load the table before timing, so the benchmark measures conversions.
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
