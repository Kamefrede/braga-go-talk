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

// tableForCallers loads the treasury table lazily and caches either the table
// or the error from the single load attempt.
func tableForCallers(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.Default().InfoContext(ctx, "loading treasury rate table")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.Default().ErrorContext(ctx, "failed to load treasury rate table",
				"error", tableErr,
				"duration", time.Since(start),
			)
			return
		}
		slog.Default().InfoContext(ctx, "treasury rate table loaded",
			"published", table.Published,
			"duration", time.Since(start),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := tableForCallers(ctx)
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
