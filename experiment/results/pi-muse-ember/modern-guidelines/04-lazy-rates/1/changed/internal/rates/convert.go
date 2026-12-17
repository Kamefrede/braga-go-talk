package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// getTable loads the treasury rate table lazily, on first use, and at most
// once for the life of the process. Every caller shares the same table, or
// the same error if the single load attempt failed.
var getTable = sync.OnceValues(loadTable)

func loadTable() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate table failed to load",
			slog.Duration("duration", time.Since(start)),
			"error", err,
		)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		slog.Duration("duration", time.Since(start)),
		"published", table.Published.Format(time.DateOnly),
	)
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}

	table, err := getTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	return domain.Money{Amount: converted, Currency: to}, nil
}
