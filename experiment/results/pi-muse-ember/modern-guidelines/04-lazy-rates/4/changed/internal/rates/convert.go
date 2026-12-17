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

// loadTreasuryTable loads the treasury table on first use and caches the
// result for the life of the process. sync.OnceValues guarantees the loader
// runs at most once, even under concurrent first use, and that every caller
// receives the same table — or the same error if loading failed (callers do
// not retry a failed load).
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	logger := slog.Default()
	logger.Info("loading treasury exchange rates")
	table, err := LoadTable()
	if err != nil {
		err = fmt.Errorf("rates: loading treasury table: %w", err)
		logger.Error("failed to load treasury exchange rates", "error", err)
		return Table{}, err
	}
	logger.Info("loaded treasury exchange rates", "published", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
//
// The treasury table is loaded lazily on the first call that needs it (see
// loadTreasuryTable), so Convert is safe for concurrent use and, after that
// first load, does not reload the table on subsequent calls.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTreasuryTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "converted amount",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
