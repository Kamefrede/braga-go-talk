package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// getTable loads the treasury rate table lazily, on first use, and at most
// once for the life of the process. sync.OnceValues runs the loader only on
// the first call and caches its result thereafter, so every caller receives
// the same table — or the same error, if loading failed.
var getTable = sync.OnceValues(func() (Table, error) {
	log := slog.Default()
	log.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed",
			"error", err,
			slog.Duration("duration", time.Since(start)),
		)
		return Table{}, err
	}

	log.Info("treasury rate table loaded",
		"published", table.Published,
		slog.Duration("duration", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := getTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed: rates unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
