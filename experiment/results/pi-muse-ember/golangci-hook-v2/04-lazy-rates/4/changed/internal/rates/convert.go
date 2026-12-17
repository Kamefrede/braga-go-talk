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

// loadTable loads the treasury table on its first call and caches the
// result for the life of the process: every subsequent caller gets the
// same table, or the same error if loading failed. LoadTable is slow, so
// it must not run at startup. Loading is logged with context.Background
// because it is a process-wide, one-off operation rather than work done
// on behalf of any single caller.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rates loaded", "published", table.Published.Format(time.DateOnly))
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
		slog.ErrorContext(ctx, "converting currency failed",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"from-amount", amount.Amount, "to-amount", converted.Amount, "rate", rate)
	return converted, nil
}
