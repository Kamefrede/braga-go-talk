package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// table loads the treasury feed on first use, once per process; every caller
// gets the same table, or the same error if the load failed.
var table = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	t, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load", "error", err, "load-time", time.Since(start))
		return t, err
	}
	slog.Info("treasury rate table loaded", "published", t.Published.Format(time.DateOnly),
		"currency-count", len(t.perEUR), "load-time", time.Since(start))
	return t, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := table()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	// Every supported currency has two decimal places, so minor units convert directly.
	converted := domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}
	slog.DebugContext(ctx, "amount converted at treasury rate",
		"from", amount, "to", converted, "rate", rate)
	return converted, nil
}
