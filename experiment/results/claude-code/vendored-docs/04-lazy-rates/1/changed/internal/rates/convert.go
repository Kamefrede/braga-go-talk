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

// treasuryTable loads the treasury rate table the first time it is called
// and hands every later caller the same table, or the same error if loading
// failed. A failure is not retried: the process keeps that error for life.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed",
			slog.Duration("took", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		slog.Duration("took", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
//
// The first call loads the treasury table, which is slow; concurrent first
// callers wait for that single load to finish.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, so >= excludes it.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Check first so the hot path doesn't build log attributes nobody reads.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.String("published", table.Published.Format(time.DateOnly)))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
