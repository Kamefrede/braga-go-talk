package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury rate table lazily on first use and then
// caches it for the life of the process. sync.OnceValues guarantees the
// loader runs at most once — even under concurrent first use — and that
// every caller receives the same table, or the same error if loading
// failed. Declaring it here does not load anything at startup.
var treasuryTable = sync.OnceValues(loadTreasuryTable)

// loadTreasuryTable fetches the table and logs the (slow) load. It runs
// outside any single caller's context, hence context.Background.
func loadTreasuryTable() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "treasury rate table failed to load",
			"error", err,
			"duration-ms", time.Since(start).Milliseconds(),
		)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration-ms", time.Since(start).Milliseconds(),
	)
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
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
		slog.ErrorContext(ctx, "conversion failed: unknown currency",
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
