package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table on first use and caches either the table
// or the error for the lifetime of the process.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rates")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rates failed",
			"duration-ms", time.Since(start).Milliseconds(),
			"error", err,
		)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rates loaded",
		"duration-ms", time.Since(start).Milliseconds(),
		"published", table.Published.Format(time.DateOnly),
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
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
	)
	return converted, nil
}
