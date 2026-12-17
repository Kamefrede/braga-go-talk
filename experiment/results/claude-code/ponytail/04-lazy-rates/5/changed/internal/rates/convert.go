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

// table loads the treasury feed on first use and hands every caller the same
// result, error included, for the life of the process.
var table = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	t, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load", "error", err, "duration", time.Since(start))
		return t, err
	}
	slog.Info("treasury rate table loaded", "published", t.Published.Format(time.DateOnly), "duration", time.Since(start))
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
		slog.WarnContext(ctx, "no treasury rate", "from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}
	converted := math.Round(float64(amount.Amount) * rate)
	// 2^63 is exactly representable; anything at or beyond it overflows int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
