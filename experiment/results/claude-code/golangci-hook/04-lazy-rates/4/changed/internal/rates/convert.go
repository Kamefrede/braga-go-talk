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
// returns that same table, or the same error, to every caller for the life of
// the process. Concurrent first callers wait for the single load to finish.
//
// The load deliberately does not use any caller's context: a cancelled first
// request must not leave a cached context error behind for everyone else.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.ErrorContext(ctx, "loading treasury rate table failed; conversions will fail until restart",
			slog.Duration("duration", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rate table loaded",
		slog.Duration("duration", time.Since(start)),
		slog.Time("published", table.Published),
		slog.Int("currency-count", len(table.perEUR)),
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
	// float64(math.MaxInt64) rounds up to 2^63, which itself does not fit.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	result := domain.Money{Amount: int64(converted), Currency: to}

	// Convert is on the request path; skip building attributes when debug
	// logging is off.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.Time("published", table.Published),
		)
	}
	return result, nil
}
