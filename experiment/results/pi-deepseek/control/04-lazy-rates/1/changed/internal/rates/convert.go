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

// cachedTable loads the treasury table the first time it is needed and shares
// the result, including any error, with every later caller.
func cachedTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.Default().InfoContext(ctx, "loading treasury rate table")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.Default().ErrorContext(ctx, "loading treasury rate table failed",
				"error", tableErr,
				"duration", time.Since(start),
			)
			return
		}
		slog.Default().InfoContext(ctx, "treasury rate table loaded",
			"published", table.Published.Format(time.DateOnly),
			"duration", time.Since(start),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := cachedTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted at treasury rate",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
