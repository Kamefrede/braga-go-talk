package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table lazily, on first use, and at most
// once for the life of the process. sync.OnceValues caches both results, so
// every caller gets the same table, or the same error if loading failed
// (loading is not retried).
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed", "error", err, "duration", time.Since(start))
		return table, err
	}

	slog.Info("loaded treasury rate table", "published", table.Published.Format(time.DateOnly), "duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "converting currency: loading treasury rate table failed",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "converting currency: no treasury rate",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "currency converted",
		"from-currency", amount.Currency, "to-currency", to,
		"amount", amount.Amount, "converted-amount", converted.Amount, "rate", rate)
	return converted, nil
}
