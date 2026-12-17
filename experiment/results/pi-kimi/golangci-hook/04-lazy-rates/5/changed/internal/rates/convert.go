package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var tableOnce = sync.OnceValues(loadTable)

// loadTable fetches the treasury table. tableOnce caches both successful and
// failed loads, so every caller observes the same result without repeating the
// slow fetch.
func loadTable() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rates failed",
			"duration", time.Since(start),
			"error", err,
		)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rates loaded",
		"duration", time.Since(start),
		"published", table.Published.Format(time.DateOnly),
	)
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := tableOnce()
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
