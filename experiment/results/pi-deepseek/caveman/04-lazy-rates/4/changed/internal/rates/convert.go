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
	tableOnce  sync.Once
	cachedRate Table
	cachedErr  error
)

func cachedTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		cachedRate, cachedErr = LoadTable()
		if cachedErr != nil {
			slog.Default().ErrorContext(ctx, "treasury rate table load failed",
				"duration", time.Since(start), "error", cachedErr)
			return
		}
		slog.Default().InfoContext(ctx, "treasury rate table loaded",
			"duration", time.Since(start), "published", cachedRate.Published)
	})
	return cachedRate, cachedErr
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
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
