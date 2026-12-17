package rates

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"grumblewick/internal/domain"
)

func TestConvert(t *testing.T) {
	feedDelay = 0
	ctx := context.Background()

	tests := []struct {
		amount domain.Money
		to     domain.Currency
		want   domain.Money
	}{
		// 10000 * 1.0815 = 10815
		{domain.Money{Amount: 10000, Currency: domain.EUR}, domain.USD, domain.Money{Amount: 10815, Currency: domain.USD}},
		// 10000 * 0.8571 / 1.0815 = 7925.10...
		{domain.Money{Amount: 10000, Currency: domain.USD}, domain.GBP, domain.Money{Amount: 7925, Currency: domain.GBP}},
		// 12345 * 0.9402 / 0.8571 = 13541.97...
		{domain.Money{Amount: 12345, Currency: domain.GBP}, domain.CHF, domain.Money{Amount: 13542, Currency: domain.CHF}},
		// 1 * 0.8571 = 0.8571, rounds up to 1
		{domain.Money{Amount: 1, Currency: domain.EUR}, domain.GBP, domain.Money{Amount: 1, Currency: domain.GBP}},
		// Same currency is unchanged.
		{domain.Money{Amount: 4242, Currency: domain.CHF}, domain.CHF, domain.Money{Amount: 4242, Currency: domain.CHF}},
	}
	for _, tt := range tests {
		got, err := Convert(ctx, tt.amount, tt.to)
		if err != nil {
			t.Errorf("Convert(%s, %s): %v", tt.amount, tt.to, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Convert(%s, %s) = %s, want %s", tt.amount, tt.to, got, tt.want)
		}
	}

	if _, err := Convert(ctx, domain.Money{Amount: 100, Currency: domain.EUR}, "JPY"); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("Convert to JPY: err = %v, want ErrUnknownCurrency", err)
	}
}

func TestTableLoadsOnce(t *testing.T) {
	for _, loadErr := range []error{nil, errors.New("treasury share unreachable")} {
		var loads atomic.Int32
		tableFor := newTableCache(func() (Table, error) {
			loads.Add(1)
			if loadErr != nil {
				return Table{}, loadErr
			}
			return Table{perEUR: map[domain.Currency]float64{domain.EUR: 1, domain.USD: 2}}, nil
		})

		var wg sync.WaitGroup
		errs := make([]error, 50)
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = convert(context.Background(), tableFor, domain.Money{Amount: 100, Currency: domain.EUR}, domain.USD)
			})
		}
		wg.Wait()

		if n := loads.Load(); n != 1 {
			t.Errorf("loadErr=%v: table loaded %d times, want 1", loadErr, n)
		}
		for i, err := range errs {
			if err != loadErr {
				t.Errorf("loadErr=%v: caller %d got error %v", loadErr, i, err)
			}
		}
	}
}

func BenchmarkConvert(b *testing.B) {
	feedDelay = 0
	ctx := context.Background()
	amount := domain.Money{Amount: 123456, Currency: domain.GBP}
	if _, err := Convert(ctx, amount, domain.USD); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Convert(ctx, amount, domain.USD); err != nil {
			b.Fatal(err)
		}
	}
}
