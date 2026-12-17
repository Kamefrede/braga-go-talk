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
// returns the same table, or the same error, to every caller after that for
// the life of the process. Concurrent first callers wait for the one load.
//
// The load deliberately ignores the caller's context: its result is shared by
// every later caller, so a cancelled request must not be able to cache an
// error for everyone else.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed; conversions are unavailable until restart",
			"duration-ms", elapsed, "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "loaded treasury rate table",
		"duration-ms", elapsed,
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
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
	// float64(math.MaxInt64) rounds up to 2^63, which is itself out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Check Enabled first so the hot path doesn't allocate the log arguments.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "converted money",
			"from", amount, "to-currency", to, "rate", rate, "result", int64(converted))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
