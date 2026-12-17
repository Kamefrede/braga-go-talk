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

// treasuryTable loads the treasury table the first time it is called and
// returns that same table, or that same error, on every call after. Callers
// that arrive while the load is in progress wait for it to finish.
var treasuryTable = sync.OnceValues(loadTreasuryTable)

func loadTreasuryTable() (Table, error) {
	// The load runs once for the whole process, on behalf of whichever
	// request happens to arrive first, so it is not tied to that request's
	// context.
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed",
			slog.Duration("load-time", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.Duration("load-time", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)))
	return table, nil
}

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
	if amount.Currency == to {
		return amount, nil
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, which is itself out of range.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.String("published", table.Published.Format(time.DateOnly)))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
