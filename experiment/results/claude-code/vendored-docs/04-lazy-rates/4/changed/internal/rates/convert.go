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
// returns that same table, or that same error, to every later caller for the
// life of the process. A failed load is not retried.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it is not tied to (or cancelled
	// by) the request that happens to trigger it.
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.ErrorContext(ctx, "treasury rate table failed to load; conversions are unavailable until restart",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rate table loaded",
		slog.Duration("elapsed", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currencies", len(table.perEUR)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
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
	// float64(math.MaxInt64) rounds up to 2^63, so >= is the overflow test.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	// Convert is on the request path; skip building attrs when debug is off.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
		)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
