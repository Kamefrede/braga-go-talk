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

var loadTableOnce = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rates loaded",
		"published", table.Published,
		"load-time", time.Since(start),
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
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
