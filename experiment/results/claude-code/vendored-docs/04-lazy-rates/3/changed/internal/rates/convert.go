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
// returns that same table, or the same error, to every caller afterwards for
// the life of the process. Concurrent first callers block until the single
// load finishes.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rate table failed to load; conversions are unavailable until restart",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}

	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("elapsed", time.Since(start)))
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
		slog.WarnContext(ctx, "no treasury rate for conversion",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Any("error", err))
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which is itself out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
