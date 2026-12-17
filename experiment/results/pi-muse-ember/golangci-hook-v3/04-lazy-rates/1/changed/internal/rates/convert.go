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

// getTable loads the treasury table lazily, at most once for the life of
// the process. Every caller shares the same table, or the same error if
// loading failed. sync.OnceValues caches both return values, so a failure
// is not retried on the next call.
var getTable = sync.OnceValues(loadTable)

func loadTable() (Table, error) {
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rates loaded", "published", table.Published.Format(time.DateOnly))
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTable()
	if err != nil {
		// Return the cached error as-is so every caller sees the same one.
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}
	converted := int64(math.Round(float64(amount.Amount) * rate))
	return domain.Money{Amount: converted, Currency: to}, nil
}
