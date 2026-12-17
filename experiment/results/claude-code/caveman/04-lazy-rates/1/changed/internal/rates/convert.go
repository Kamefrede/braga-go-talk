package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// The treasury table is loaded on first use, once for the life of the
// process. Every caller gets the same table, or the same error if loading
// failed; a failed load is not retried.
var (
	tableOnce sync.Once
	table     Table
	tableErr  error
)

// treasuryTable returns the process-wide treasury table, loading it on the
// first call. Callers that arrive while the load is running wait for it.
func treasuryTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		log := slog.Default()
		log.InfoContext(ctx, "loading treasury rate table")
		start := time.Now()
		table, tableErr = LoadTable()
		if tableErr != nil {
			log.ErrorContext(ctx, "loading treasury rate table failed",
				slog.Duration("elapsed", time.Since(start)),
				slog.Any("error", tableErr))
			return
		}
		log.InfoContext(ctx, "treasury rate table loaded",
			slog.Duration("elapsed", time.Since(start)),
			slog.String("published", table.Published.Format(time.DateOnly)),
			slog.Int("currency-count", len(table.perEUR)))
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := treasuryTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which is itself out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Check the level first so the hot path does not allocate log attributes.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
