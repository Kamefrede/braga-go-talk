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

// loadTreasuryTable loads the treasury rate table on first use and caches
// the result for the life of the process. Every caller shares the same
// table, or the same error if loading failed. Loading is deferred until
// first use so startup is not delayed by the slow treasury feed.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	logger := slog.Default()
	logger.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		logger.Error("failed to load treasury rate table",
			slog.Duration("duration", time.Since(start)),
			"error", err,
		)
		return Table{}, err
	}

	logger.Info("loaded treasury rate table",
		slog.Duration("duration", time.Since(start)),
		slog.Time("published", table.Published),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTreasuryTable()
	if err != nil {
		// Return the cached error unwrapped so every caller gets the same one.
		slog.Default().ErrorContext(ctx, "conversion failed: rates unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
