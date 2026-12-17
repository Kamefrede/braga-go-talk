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

// getTable loads the treasury table lazily, on first use, and at most once
// for the life of the process. Constructing the OnceValues function does
// not call LoadTable, so nothing is loaded at startup. Every caller shares
// the same table, and — if loading failed — the same error; the load is
// never retried.
var getTable = sync.OnceValues(loadTable)

func loadTable() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed",
			"error", err,
			slog.Duration("elapsed", time.Since(start)),
		)
		return Table{}, err
	}

	slog.Info("loaded treasury rate table",
		slog.Time("published", table.Published),
		slog.Duration("elapsed", time.Since(start)),
	)
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
