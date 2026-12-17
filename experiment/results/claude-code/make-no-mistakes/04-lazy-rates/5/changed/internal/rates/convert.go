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

// treasuryTable loads the treasury rate table the first time it is called and
// then hands every caller, concurrent or later, that same table, or the same
// error if loading failed. The feed is slow, so nothing loads it at startup.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed",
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

	// Halves round away from zero. Anything outside int64 cannot be
	// represented, and converting it would give a garbage amount.
	converted := math.Round(float64(amount.Amount) * rate)
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Check first so the hot path doesn't pay for building log attributes.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			"from-currency", amount.Currency,
			"to-currency", to,
			"rate", rate,
			"rates-published", table.Published.Format(time.DateOnly),
		)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
