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

// rateTable lazily loads the treasury table once for the life of the process.
// Every caller receives the same table, or the same error if loading failed.
var rateTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.InfoContext(context.Background(), "loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		err = fmt.Errorf("rates: loading table: %w", err)
		slog.ErrorContext(context.Background(), "treasury rate table unavailable", "error", err)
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
	table, err := rateTable()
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
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
	)
	return converted, nil
}
