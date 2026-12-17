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

// loadTable loads the treasury rate table on first use, and only once for
// the life of the process. sync.OnceValues caches both the table and any
// error, so every caller receives the same table or the same error.
//
// The load does not use any single caller's context: that context may be
// cancelled (e.g. its request may end) while other callers still need the
// table. Logging is likewise done without a caller's context, and only
// inside the once-only function, so it happens exactly once rather than
// on every conversion.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury exchange rates")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		err = fmt.Errorf("rates: loading treasury table: %w", err)
		slog.Error("treasury exchange rates failed to load", "error", err, "duration", time.Since(start))
		return Table{}, err
	}

	slog.Info("treasury exchange rates loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start))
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
		return domain.Money{}, err
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
