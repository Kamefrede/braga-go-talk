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

// loadTable loads the treasury rate table once for the life of the process.
// Every caller receives the same table, or the same error if loading failed.
func loadTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rates")
		loaded, err := LoadTable()
		if err != nil {
			tableErr = err
			slog.ErrorContext(ctx, "loading treasury rates failed",
				slog.String("error", err.Error()),
				slog.Duration("duration", time.Since(start)),
			)
			return
		}
		table = loaded
		slog.InfoContext(ctx, "treasury rates loaded",
			slog.String("published", table.Published.Format(time.DateOnly)),
			slog.Duration("duration", time.Since(start)),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable(ctx)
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
	slog.DebugContext(ctx, "converted amount",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("amount", amount.Amount),
		slog.Int64("converted-amount", converted.Amount),
	)
	return converted, nil
}
