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

// loadTable lazily loads the treasury table once for the life of the process.
// Every caller receives the same table, or the same loading error.
func loadTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		log := slog.Default()
		start := time.Now()
		log.InfoContext(ctx, "loading treasury rates")

		cachedTable, tableErr = LoadTable()
		if tableErr != nil {
			log.ErrorContext(ctx, "loading treasury rates failed", "error", tableErr, "duration", time.Since(start))
			return
		}
		log.InfoContext(ctx, "treasury rates loaded",
			"published", cachedTable.Published.Format(time.DateOnly),
			"duration", time.Since(start),
		)
	})
	return cachedTable, tableErr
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
		slog.Default().WarnContext(ctx, "conversion rate unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
	)
	return converted, nil
}
