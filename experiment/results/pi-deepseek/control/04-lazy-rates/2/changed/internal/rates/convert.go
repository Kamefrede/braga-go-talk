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
	tableOnce   sync.Once
	cachedTable Table
	tableErr    error
)

// cachedTable loads the treasury rate table once for the life of the process.
// Every caller receives the same table, or the same error if loading failed.
func getTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		cachedTable, tableErr = LoadTable()
		if tableErr != nil {
			slog.Default().ErrorContext(ctx, "loading treasury rate table failed",
				"error", tableErr,
				"duration-ms", time.Since(start).Milliseconds(),
			)
			return
		}
		slog.Default().InfoContext(ctx, "treasury rate table loaded",
			"published", cachedTable.Published.Format(time.DateOnly),
			"duration-ms", time.Since(start).Milliseconds(),
		)
	})
	return cachedTable, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTable(ctx)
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
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
