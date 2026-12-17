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

var (
	tableOnce sync.Once
	table     Table
	tableErr  error
)

// currentTable loads the treasury table on first use and then returns the
// same table, or the same error, to every caller for the life of the process.
func currentTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rate table")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rate table failed",
				"error", tableErr,
				"duration", time.Since(start),
			)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded",
			"published", table.Published.Format(time.DateOnly),
			"duration", time.Since(start),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	rates, err := currentTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := rates.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	if math.IsNaN(converted) || converted < float64(math.MinInt64) || converted >= float64(math.MaxInt64) {
		return domain.Money{}, fmt.Errorf("rates: converting %v to %s: amount out of range", amount, to)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
