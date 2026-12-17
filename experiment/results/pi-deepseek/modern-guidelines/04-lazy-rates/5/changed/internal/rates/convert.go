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
	tableOnce sync.Once
	table     Table
	tableErr  error
)

// cachedTable loads the treasury table at most once for the life of the
// process. Every caller receives the same table, or the same loading error.
func cachedTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rates")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rates failed",
				"duration", time.Since(start),
				"error", tableErr,
			)
			return
		}
		slog.InfoContext(ctx, "treasury rates loaded",
			"published", table.Published.Format(time.DateOnly),
			"duration", time.Since(start),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := cachedTable(ctx)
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
	slog.DebugContext(ctx, "amount converted",
		"from", amount,
		"to", converted,
		"rate", rate,
	)
	return converted, nil
}
