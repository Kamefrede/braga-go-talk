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
// returns the same table, or the same error, to every caller after that for
// the life of the process. Concurrent first callers wait for the one load.
//
// The load deliberately ignores callers' contexts: it is shared by everyone,
// so one request being cancelled must not poison the table for the rest.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed; conversions will be unavailable until restart",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		slog.Duration("elapsed", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit (halves away from zero).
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
	slog.DebugContext(ctx, "amount converted at treasury rate",
		slog.Any("from", amount),
		slog.Any("to", converted),
		slog.Float64("rate", rate))
	return converted, nil
}
