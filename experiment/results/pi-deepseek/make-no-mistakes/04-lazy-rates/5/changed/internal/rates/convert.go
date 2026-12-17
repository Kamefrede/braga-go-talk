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

// treasuryTable returns the treasury rate table, loading it on first use.
// Every caller receives the result of that single load, including any error.
func treasuryTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rates")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rates failed",
				"error", tableErr,
				"duration", time.Since(start),
			)
			return
		}
		slog.InfoContext(ctx, "treasury rates loaded",
			"published", table.Published,
			"duration", time.Since(start),
		)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	rates, err := treasuryTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := rates.Rate(amount.Currency, to)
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
		"amount", amount.Amount,
		"rate", rate,
		"converted", converted.Amount,
	)
	return converted, nil
}
