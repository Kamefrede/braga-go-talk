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

// loadTable fetches the treasury rate table on first use and caches it for
// the life of the process: every caller receives the same table, or the same
// error if loading failed. The load runs outside any single caller's context
// because its result is shared by all future callers.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	slog.Default().InfoContext(ctx, "loading treasury rate table")

	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "treasury rate table load failed", "error", err)
		return Table{}, err
	}

	slog.Default().InfoContext(ctx, "treasury rate table loaded",
		slog.Duration("load-duration", time.Since(start)),
		slog.String("published-date", table.Published.Format(time.DateOnly)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
