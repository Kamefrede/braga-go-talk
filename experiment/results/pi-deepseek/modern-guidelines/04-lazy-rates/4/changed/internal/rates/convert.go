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

// loadTreasuryTable fetches the treasury feed at most once for the lifetime of
// the process. Concurrent callers share the result of the single load.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.InfoContext(context.Background(), "loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTreasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.DebugContext(ctx, "currency converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted,
		"rate", rate,
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
