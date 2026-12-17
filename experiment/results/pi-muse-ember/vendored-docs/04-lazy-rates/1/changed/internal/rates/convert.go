package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable lazily loads the treasury rate table on first use and caches
// the result for the life of the process. sync.OnceValues guarantees the
// loader runs exactly once, even under concurrent first use, and that every
// caller receives the same table or the same error.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury exchange rates")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury exchange rates",
			"error", err,
			slog.Duration("duration", time.Since(start)))
		return Table{}, err
	}

	slog.Info("loaded treasury exchange rates",
		slog.Time("published", table.Published),
		slog.Duration("duration", time.Since(start)))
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
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.Default().DebugContext(ctx, "amount converted",
			"from-currency", amount.Currency,
			"to-currency", to,
			"from-amount", amount.Amount,
			"to-amount", converted.Amount,
			"rate", rate)
	}
	return converted, nil
}
