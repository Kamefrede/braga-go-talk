package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily: on the first call only, once
// for the life of the process. Every caller gets the same table, or the
// same error if loading failed. shortcut: a failed load is never retried.
var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("rates: loading treasury table failed", "error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("rates: treasury table loaded",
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
	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "rates: amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"amount", amount.Amount, "converted-amount", converted.Amount)
	return converted, nil
}
