package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var loadTableOnce = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed",
			slog.Duration("duration", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.Time("published", table.Published),
		slog.Duration("duration", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTableOnce()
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
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("from-amount", amount.Amount),
		slog.Int64("to-amount", converted.Amount),
	)
	return converted, nil
}
