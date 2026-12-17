package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTreasuryTable loads the treasury table at most once for the life of
// the process, the first time it is needed. sync.OnceValues memoises both
// the table and any error from loading it, so every caller receives the
// same result and a failed load is never retried.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury exchange rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury exchange rate table",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}

	slog.Info("loaded treasury exchange rate table",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := loadTreasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	if err := ctx.Err(); err != nil {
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
