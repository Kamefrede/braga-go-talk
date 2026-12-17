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
// returns that same table, or that same error, to every caller for the life
// of the process. Concurrent first callers wait for the one load in flight.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load; conversions are unavailable until restart",
			slog.Duration("load-time", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		slog.Time("published", table.Published),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("load-time", time.Since(start)))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if amount.Currency == to {
		return amount, nil
	}

	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which is itself out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.Time("rate-published", table.Published))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
