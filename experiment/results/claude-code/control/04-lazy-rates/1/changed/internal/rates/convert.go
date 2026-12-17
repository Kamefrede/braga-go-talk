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
// hands every caller, concurrent or later, that same table or that same
// error. The feed is never fetched again for the life of the process.
//
// sync.OnceValues is used rather than sync.Once so that a panic in LoadTable
// is re-raised for every caller instead of leaving later callers with an
// empty table and a nil error.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	log := slog.Default().With("component", "rates")
	log.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed; conversions will be unavailable until restart",
			"error", err, "duration", time.Since(start))
		return Table{}, err
	}

	log.Info("treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
//
// The first call loads the treasury table, which is slow; ctx is not used to
// cancel that load, because the result is shared by every later caller.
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
	// 2^63 is exactly representable; anything at or beyond it would overflow int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Checked first so the hot path doesn't build log attributes nobody reads.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			"component", "rates",
			"from", amount.String(),
			"to-currency", to,
			"rate", rate,
			"published", table.Published.Format(time.DateOnly))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
