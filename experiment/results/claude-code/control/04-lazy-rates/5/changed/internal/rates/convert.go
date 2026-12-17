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
// hands every later caller the same table, or the same error, for the life of
// the process. The feed is slow, so it is not loaded until a conversion needs
// it.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it must not be tied to the
	// context (and cancellation) of whichever request happened to trigger it.
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.ErrorContext(ctx, "loading treasury rate table failed",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rate table loaded",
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
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "converted at treasury rate",
			slog.String("from", amount.String()),
			slog.String("to", converted.String()),
			slog.Float64("rate", rate))
	}
	return converted, nil
}
