package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury rate table the first time it is called and
// returns that same table, or that same error, to every later caller for the
// life of the process. Concurrent first callers wait for the one load.
//
// The load is not tied to any one request, so it logs with a background
// context and cannot be cancelled by the request that happened to trigger it.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rate table failed to load",
			slog.Duration("load-time", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("load-time", time.Since(start)),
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
	// LogAttrs avoids boxing the attributes when debug logging is off.
	slog.Default().LogAttrs(ctx, slog.LevelDebug, "treasury rate applied",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Float64("rate", rate),
		slog.Int64("from-amount", amount.Amount),
		slog.Int64("to-amount", converted.Amount),
	)
	return converted, nil
}
