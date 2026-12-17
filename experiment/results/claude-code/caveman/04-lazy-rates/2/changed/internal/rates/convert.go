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

// treasuryTable loads the treasury table the first time it is called and
// returns that same table, or that same error, on every later call for the
// life of the process. Concurrent first callers wait for the one load.
var treasuryTable = newTableCache(LoadTable)

// newTableCache wraps load so that it runs at most once, logging the outcome.
// The load is not tied to any caller's context: it is shared by every caller,
// so one cancelled request must not poison the table for the rest.
func newTableCache(load func() (Table, error)) func() (Table, error) {
	return sync.OnceValues(func() (Table, error) {
		log := slog.Default()
		log.Info("loading treasury rate table")
		start := time.Now()
		table, err := load()
		if err != nil {
			log.Error("loading treasury rate table failed",
				slog.Duration("elapsed", time.Since(start)),
				slog.Any("error", err))
			return Table{}, err
		}
		log.Info("treasury rate table loaded",
			slog.Duration("elapsed", time.Since(start)),
			slog.String("published", table.Published.Format(time.DateOnly)),
			slog.Int("currency-count", len(table.perEUR)))
		return table, nil
	})
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	return convert(ctx, treasuryTable, amount, to)
}

func convert(ctx context.Context, tableFor func() (Table, error), amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := tableFor()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	// Half away from zero. Every currency we hold has two decimal places, so
	// minor units convert directly.
	converted := math.Round(float64(amount.Amount) * rate)
	// -2^63 is exactly representable; 2^63 is the first float64 past MaxInt64.
	if converted < math.MinInt64 || converted >= math.MaxInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	result := domain.Money{Amount: int64(converted), Currency: to}

	// Guarded so the hot path doesn't format money when debug is off.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "converted at treasury rate",
			slog.String("from", amount.String()),
			slog.String("to", result.String()),
			slog.Float64("rate", rate))
	}
	return result, nil
}
