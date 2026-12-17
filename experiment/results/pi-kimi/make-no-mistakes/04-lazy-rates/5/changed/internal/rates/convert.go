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
	tableOnce sync.Once
	table     Table
	tableErr  error
)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	tableOnce.Do(func() {
		slog.InfoContext(ctx, "loading treasury rates")
		start := time.Now()
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rates failed", "error", tableErr)
			return
		}
		slog.InfoContext(ctx, "treasury rates loaded",
			"published", table.Published,
			"elapsed", time.Since(start),
		)
	})
	if tableErr != nil {
		return domain.Money{}, tableErr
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
		"from", amount,
		"to", converted,
		"rate", rate,
	)
	return converted, nil
}
