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
// returns that same table, or that same error, to every caller after that.
// Concurrent first callers wait for the one load in progress.
//
// The load is shared by every request, so it is not tied to the context of
// whichever request happened to trigger it.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed",
			slog.Duration("load-time", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}

	slog.InfoContext(ctx, "treasury rate table loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
		slog.Duration("load-time", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: treasury rate table unavailable: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}
	// Checked first so the hot path doesn't build attributes nobody will see.
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Float64("rate", rate),
			slog.Int64("from-amount", amount.Amount),
			slog.Int64("to-amount", converted.Amount),
		)
	}
	return converted, nil
}
