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
// life of the process. Concurrent first callers wait for the single load.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load; conversions are unavailable until restart",
			"error", err,
			"duration-ms", time.Since(start).Milliseconds(),
		)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration-ms", time.Since(start).Milliseconds(),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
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
	// float64(math.MaxInt64) rounds up to 2^63, so >= is the correct bound.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	result := domain.Money{Amount: int64(converted), Currency: to}
	// Check the level first so the hot path doesn't build log attributes
	// that would be thrown away.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			"from-currency", amount.Currency,
			"to-currency", to,
			"rate", rate,
			"rates-published", table.Published.Format(time.DateOnly),
		)
	}
	return result, nil
}
