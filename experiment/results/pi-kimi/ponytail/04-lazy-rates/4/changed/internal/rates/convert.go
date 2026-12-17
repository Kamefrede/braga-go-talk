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
	tableOnce     sync.Once
	treasuryTable Table
	tableErr      error
)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rate table")
		treasuryTable, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rate table failed", "error", tableErr)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded",
			"published", treasuryTable.Published,
			"duration", time.Since(start),
		)
	})
	if tableErr != nil {
		return domain.Money{}, tableErr
	}

	rate, err := treasuryTable.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
