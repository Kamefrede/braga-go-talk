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
	table      Table
	tableError error
)

func cachedTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		table, tableError = LoadTable()
		if tableError != nil {
			slog.ErrorContext(ctx, "treasury rate table load failed",
				slog.Duration("duration", time.Since(start)),
				slog.Any("error", tableError),
			)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded",
			slog.Time("published", table.Published),
			slog.Duration("duration", time.Since(start)),
		)
	})
	return table, tableError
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
