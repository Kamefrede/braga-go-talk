package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury table the first time it is called and
// returns that same table, or that same error, on every later call. Loading
// is slow, so it is deferred until a conversion actually needs it rather than
// done at startup. A failed load is not retried for the life of the process.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it is not tied to the context
	// of whichever request happened to trigger it.
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.ErrorContext(ctx, "loading treasury rate table failed",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rate table loaded",
		slog.Duration("elapsed", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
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

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	// Check the level first: building the attributes allocates even when
	// debug logging is off, and conversions are on the request path.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.Int64("amount", amount.Amount),
			slog.Int64("converted-amount", converted.Amount),
		)
	}
	return converted, nil
}
