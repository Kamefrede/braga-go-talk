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
// returns that same table, or that same error, on every later call. Callers
// that arrive while the load is in progress wait for it to finish. A failed
// load is not retried: the error sticks for the life of the process.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it deliberately does not run
	// under any one request's context: a client that hangs up must not
	// leave everyone else with a cancellation error.
	log := slog.Default().With(slog.String("component", "rates"))
	log.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	log.Info("treasury rate table loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("elapsed", time.Since(start)))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: treasury rate table unavailable: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	// Convert sits on a hot path, so only build the attributes if someone is
	// listening at debug level.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("component", "rates"),
			slog.String("from", amount.String()),
			slog.String("to", converted.String()),
			slog.Float64("rate", rate),
			slog.String("published", table.Published.Format(time.DateOnly)))
	}
	return converted, nil
}
