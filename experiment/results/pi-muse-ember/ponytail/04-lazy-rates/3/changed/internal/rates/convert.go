package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily, on first use, and at most once:
// every caller shares the same table, or the same error. It is not loaded
// at startup.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.InfoContext(context.Background(), "loading treasury rates")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rates loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start))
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
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
