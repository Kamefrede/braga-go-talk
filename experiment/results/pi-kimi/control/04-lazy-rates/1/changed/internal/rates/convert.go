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
	tableOnce  sync.Once
	rateTable  Table
	tableError error
)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rate table")
		rateTable, tableError = LoadTable()
		if tableError != nil {
			slog.ErrorContext(ctx, "treasury rate table load failed",
				"duration", time.Since(start),
				"error", tableError,
			)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded",
			"published", rateTable.Published,
			"duration", time.Since(start),
		)
	})
	if tableError != nil {
		return domain.Money{}, tableError
	}

	rate, err := rateTable.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
