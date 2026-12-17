package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// getTreasuryTable lazily loads the treasury rate table on first use.
//
// sync.OnceValues runs the loader at most once for the life of the process:
// concurrent callers wait for that single load, and every caller thereafter
// receives the same table — or, if loading failed, the same error. The
// loader is not run at startup (or in init); it runs only when first called.
var getTreasuryTable = sync.OnceValues(func() (Table, error) {
	// OnceValues has no context of its own, so log against Background:
	// this happens once, on behalf of whichever caller arrived first,
	// and must not be tied to that caller's cancellation.
	ctx := context.Background()
	start := time.Now()
	slog.InfoContext(ctx, "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "failed to load treasury rate table",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}

	slog.InfoContext(ctx, "loaded treasury rate table",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTreasuryTable()
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed: rates unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
