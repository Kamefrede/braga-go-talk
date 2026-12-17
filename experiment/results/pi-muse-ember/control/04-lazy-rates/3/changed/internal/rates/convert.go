package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury rate table lazily, on first use.
//
// sync.OnceValues guarantees LoadTable runs exactly once for the life of
// the process: concurrent callers block until that first load finishes,
// and every caller receives the same table. If loading fails, the same
// error is returned to every caller (loading is not retried).
var treasuryTable = sync.OnceValues(func() (Table, error) {
	slog.Info("rates: loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("rates: loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.Info("rates: loaded treasury rate table", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}

	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	if converted > math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows %s", amount, to, to)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
