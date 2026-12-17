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

// treasuryTable loads the treasury feed lazily, on first use.
//
// sync.OnceValues runs the loader at most once for the life of the
// process: concurrent and later callers all receive the same Table, or
// the same error if loading failed, without blocking on a reload. The
// feed is therefore not fetched at startup, only when a conversion
// first needs it.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	logger := slog.Default()
	start := time.Now()
	logger.InfoContext(context.Background(), "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		logger.ErrorContext(context.Background(), "failed to load treasury rate table",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}

	logger.InfoContext(context.Background(), "loaded treasury rate table",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: loading treasury rate table: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "amount converted",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"converted-amount", converted.Amount,
		)
	}
	return converted, nil
}
