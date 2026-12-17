package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rates table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rates table failed", "error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("treasury rates table loaded",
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
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
