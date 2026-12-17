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
		slog.InfoContext(ctx, "loading exchange rates")
		table, tableError = LoadTable()
		if tableError != nil {
			slog.ErrorContext(ctx, "loading exchange rates failed", "error", tableError, "duration", time.Since(start))
			return
		}
		slog.InfoContext(ctx, "exchange rates loaded", "published", table.Published.Format(time.DateOnly), "duration", time.Since(start))
	})
	return table, tableError
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := cachedTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
