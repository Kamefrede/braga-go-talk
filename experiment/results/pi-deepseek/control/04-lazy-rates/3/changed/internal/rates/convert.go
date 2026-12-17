package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var (
	tableOnce   sync.Once
	cachedTable Table
	cachedErr   error
)

// loadTable loads the treasury table at most once for the life of the process.
// Every caller gets the same table or the same error.
func loadTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		logger := slog.Default()
		start := time.Now()
		logger.InfoContext(ctx, "loading treasury rates table")

		cachedTable, cachedErr = LoadTable()
		if cachedErr != nil {
			logger.ErrorContext(ctx, "loading treasury rates table failed",
				"error", cachedErr,
				"duration", time.Since(start),
			)
			return
		}
		logger.InfoContext(ctx, "treasury rates table loaded",
			"published", cachedTable.Published,
			"duration", time.Since(start),
		)
	})
	return cachedTable, cachedErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	logger := slog.Default()
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		if logger.Enabled(ctx, slog.LevelDebug) {
			logger.DebugContext(ctx, "conversion rate unavailable",
				"from-currency", amount.Currency,
				"to-currency", to,
				"error", err,
			)
		}
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	if logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted",
			"from-currency", amount.Currency,
			"to-currency", to,
			"from-amount", amount.Amount,
			"to-amount", converted.Amount,
			"rate", rate,
		)
	}
	return converted, nil
}
