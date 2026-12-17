package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTableOnce loads the treasury table lazily, on first use, and at most
// once for the life of the process. Every caller gets the same table, or
// the same error if loading failed; a failed load is never retried.
var loadTableOnce = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rates failed to load", "error", err)
		return Table{}, err
	}
	slog.Info("treasury rates loaded", "published", table.Published.Format("2006-01-02"))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, fmt.Errorf("rates: convert: %w", err)
	}

	table, err := loadTableOnce()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: convert: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.DebugContext(ctx, "conversion skipped: no rate",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"amount", amount.Amount, "converted-amount", converted.Amount, "rate", rate)
	return converted, nil
}
