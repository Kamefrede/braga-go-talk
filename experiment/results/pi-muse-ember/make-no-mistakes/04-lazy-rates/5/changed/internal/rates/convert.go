package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTreasuryTable loads the treasury table lazily, exactly once for the
// life of the process, and returns the same result to every caller: the
// successfully loaded table, or the same error if loading failed.
// sync.OnceValues provides those guarantees — nothing is loaded until the
// first call, concurrent callers wait for that single load, and later
// callers get the cached values without re-running the loader (in
// particular, a failed load is never retried).
var loadTreasuryTableOnce = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("rates: loading treasury table failed", "error", err)
		return Table{}, err
	}
	slog.Info("rates: loaded treasury table", "published", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := loadTreasuryTableOnce()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	return domain.Money{
		Amount:   int64(converted),
		Currency: to,
	}, nil
}
