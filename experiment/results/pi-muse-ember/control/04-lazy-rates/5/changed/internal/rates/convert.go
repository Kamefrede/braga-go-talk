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

// loadTreasuryTable loads the treasury rate table lazily, on first use, and
// at most once for the life of the process: sync.OnceValues runs the loader
// exactly once, makes concurrent callers wait for that single load, and
// caches both the table and any error for every subsequent caller. The
// loader takes no context, so no single caller's context can poison the
// cached result for everyone else.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed", "error", err)
		return Table{}, fmt.Errorf("rates: loading treasury table: %w", err)
	}
	slog.Info("loaded treasury rate table", "published", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTreasuryTable()
	if err != nil {
		// The load failure itself is logged once, inside the loader; this
		// log ties the failure to the caller's context.
		slog.ErrorContext(ctx, "treasury rate table unavailable", "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.DebugContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
