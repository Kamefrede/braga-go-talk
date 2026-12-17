package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table lazily, on first use, and at most
// once for the life of the process. sync.OnceValues caches both the table
// and any error, so every caller receives the same table or the same error.
// Constructing it here does not call LoadTable; that happens only when
// loadTable is first invoked by Convert.
var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Default().Info("rates: loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.Default().Error("rates: loading treasury rate table failed",
			"duration", time.Since(start),
			"error", err)
		return Table{}, err
	}

	slog.Default().Info("rates: treasury rate table loaded",
		"published", table.Published,
		"duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		// Return the cached error unchanged so every caller gets the same one.
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	return domain.Money{Amount: converted, Currency: to}, nil
}
