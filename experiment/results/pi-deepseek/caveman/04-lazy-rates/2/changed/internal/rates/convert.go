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

func loadTableOnce(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "rates: loading treasury table failed", "error", tableErr, "duration", time.Since(start))
			return
		}
		slog.InfoContext(ctx, "rates: treasury table loaded", "published", table.Published.Format(time.DateOnly), "duration", time.Since(start))
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := loadTableOnce(ctx)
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
