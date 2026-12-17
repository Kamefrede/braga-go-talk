package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTreasuryTable loads the treasury feed lazily, at most once per process.
// Every caller receives the same table or the same loading error.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.InfoContext(context.Background(), "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "failed to load treasury rate table",
			"error", err,
			"duration-ms", time.Since(start).Milliseconds(),
		)
		return Table{}, err
	}

	slog.InfoContext(context.Background(), "loaded treasury rate table",
		"published", table.Published.Format(time.DateOnly),
		"duration-ms", time.Since(start).Milliseconds(),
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
	)
	return converted, nil
}
