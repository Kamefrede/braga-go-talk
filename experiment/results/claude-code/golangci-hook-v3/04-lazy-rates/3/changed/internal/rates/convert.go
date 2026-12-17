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

// loadedTable loads the treasury table the first time it is called and hands
// every caller, for the life of the process, that same table or that same
// error. A failed load is not retried.
//
// The load is shared by every request, so it logs with a background context
// rather than the context of whichever request happened to trigger it.
var loadedTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rate table failed to load", "duration", time.Since(start), "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadedTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which is out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	result := domain.Money{Amount: int64(converted), Currency: to}

	// Building the attributes allocates; skip it when debug logging is off.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			"from", amount.String(),
			"to", result.String(),
			"rate", rate,
			"published", table.Published.Format(time.DateOnly),
		)
	}
	return result, nil
}
