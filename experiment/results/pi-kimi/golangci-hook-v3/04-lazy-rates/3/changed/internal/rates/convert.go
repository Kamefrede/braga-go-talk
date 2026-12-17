package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury rates failed",
			slog.Duration("load-duration", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rates loaded",
		slog.Time("published-at", table.Published),
		slog.Duration("load-duration", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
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
		slog.Int64("from-amount", amount.Amount),
		slog.String("to-currency", string(to)),
		slog.Int64("to-amount", converted.Amount),
	)
	return converted, nil
}
