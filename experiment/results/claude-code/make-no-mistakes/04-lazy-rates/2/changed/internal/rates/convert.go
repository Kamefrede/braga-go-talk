package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math/big"
	"strconv"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// The treasury table is loaded lazily, at most once per process. Every caller
// gets the same table, or the same error if loading failed; a failed load is
// not retried.
var (
	tableOnce sync.Once
	table     Table
	tableErr  error
)

// treasuryTable returns the process-wide treasury table, loading it on first
// use. Concurrent callers wait for the single load to finish.
func treasuryTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		log := slog.Default()
		log.InfoContext(ctx, "loading treasury rates")
		start := time.Now()
		// sync.Once counts a panicking call as done, so turn a panic into the
		// error every later caller sees instead of an empty table.
		defer func() {
			if v := recover(); v != nil {
				table, tableErr = Table{}, fmt.Errorf("rates: loading treasury feed panicked: %v", v)
				log.ErrorContext(ctx, "loading treasury rates failed",
					slog.Int64("duration-ms", time.Since(start).Milliseconds()),
					slog.Any("error", tableErr),
				)
			}
		}()
		table, tableErr = LoadTable()
		if tableErr != nil {
			log.ErrorContext(ctx, "loading treasury rates failed",
				slog.Int64("duration-ms", time.Since(start).Milliseconds()),
				slog.Any("error", tableErr),
			)
			return
		}
		log.InfoContext(ctx, "treasury rates loaded",
			slog.Int64("duration-ms", time.Since(start).Milliseconds()),
			slog.String("published", table.Published.Format(time.DateOnly)),
			slog.Int("currency-count", len(table.perEUR)),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit. Halves round away from zero.
//
// The arithmetic is exact: the rates are taken as the decimals the treasury
// published, so ties are detected correctly rather than lost to
// floating-point error.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := treasuryTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	fromRate, err := t.decimalRate(amount.Currency)
	if err != nil {
		return domain.Money{}, err
	}
	toRate, err := t.decimalRate(to)
	if err != nil {
		return domain.Money{}, err
	}

	// amount * to-per-EUR / from-per-EUR
	exact := new(big.Rat).SetInt64(amount.Amount)
	exact.Mul(exact, toRate)
	exact.Quo(exact, fromRate)

	converted, ok := roundHalfAwayFromZero(exact)
	if !ok {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	slog.Default().DebugContext(ctx, "amount converted",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("from-amount", amount.Amount),
		slog.Int64("to-amount", converted),
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}

// decimalRate returns the euro rate of c as the exact decimal published in the
// feed. The shortest representation of the parsed float64 round-trips to the
// feed's text, e.g. "0.8571".
func (t Table) decimalRate(c domain.Currency) (*big.Rat, error) {
	rate, ok := t.perEUR[c]
	if !ok {
		return nil, fmt.Errorf("rates: no rate for %s: %w", c, domain.ErrUnknownCurrency)
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'g', -1, 64))
	if !ok {
		return nil, fmt.Errorf("rates: bad rate %v for %s", rate, c)
	}
	return r, nil
}

// roundHalfAwayFromZero rounds x to the nearest integer, rounding halves away
// from zero. It reports false if the result does not fit in an int64.
func roundHalfAwayFromZero(x *big.Rat) (int64, bool) {
	num, den := x.Num(), x.Denom() // den > 0
	quo, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// |rem| < den; round away from zero when 2|rem| >= den.
	if new(big.Int).Lsh(new(big.Int).Abs(rem), 1).Cmp(den) >= 0 {
		if num.Sign() < 0 {
			quo.Sub(quo, big.NewInt(1))
		} else {
			quo.Add(quo, big.NewInt(1))
		}
	}
	if !quo.IsInt64() {
		return 0, false
	}
	return quo.Int64(), true
}
