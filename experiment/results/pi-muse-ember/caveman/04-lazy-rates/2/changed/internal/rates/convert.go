package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table at most once, lazily on first use.
// sync.OnceValues makes every caller wait for that single load and
// receive the same table — or the same error, if the load failed.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed", "error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("treasury rate table loaded", "published", table.Published.Format(time.DateOnly), "duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed: treasury rate table unavailable",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
