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

// treasuryTable loads the treasury rate table the first time it is called and
// returns that same table, or that same error, to every caller after it. A
// failed load is not retried; the process has to be restarted to try again.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it is not tied to the context of
	// whichever request happened to trigger it.
	ctx := context.Background()
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rate table load failed",
			slog.Duration("load-time", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("load-time", time.Since(start)))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which itself overflows int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %v to %s overflows", amount, to)
	}
	result := domain.Money{Amount: int64(converted), Currency: to}

	slog.DebugContext(ctx, "amount converted at treasury rate",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Float64("rate", rate),
		slog.String("rates-published", table.Published.Format(time.DateOnly)))
	return result, nil
}
