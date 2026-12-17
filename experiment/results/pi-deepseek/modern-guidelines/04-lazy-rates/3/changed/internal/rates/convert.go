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

// loadTable loads the treasury table lazily and at most once for the lifetime
// of the process. Every caller receives the same table or the same error.
var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"elapsed", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: loading rate table: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.WarnContext(ctx, "conversion rate unavailable",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "converted amount",
		"from-currency", amount.Currency, "to-currency", to,
		"from-amount", amount.Amount, "to-amount", converted.Amount)
	return converted, nil
}
