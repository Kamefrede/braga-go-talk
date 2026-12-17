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
// returns that same table, or the same error, to every later caller for the
// life of the process. Concurrent first callers wait for the one load.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load; conversions unavailable until restart",
			"error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration", time.Since(start))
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
	// float64(math.MaxInt64) rounds up to 2^63, which does not fit in an int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	result := domain.Money{Amount: int64(converted), Currency: to}
	// Check first so the hot path does not format arguments that get dropped.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			"from", amount.String(), "to", result.String(), "rate", rate)
	}
	return result, nil
}
