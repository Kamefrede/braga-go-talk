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

// treasuryTable loads the treasury rate table on first use and memoises the
// result for the life of the process: every caller receives the same table,
// or the same error if loading failed. Loading is deferred until Convert is
// first called so that startup does not pay the cost of the slow feed.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	// The load is for the life of the process, not tied to any single
	// request, so log with a background context rather than a caller's.
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury exchange rates failed",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "loaded treasury exchange rates",
		"published", table.Published,
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "currency converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
		"rates-published", table.Published,
	)
	return converted, nil
}
