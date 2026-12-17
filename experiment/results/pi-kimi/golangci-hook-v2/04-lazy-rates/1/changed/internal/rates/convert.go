package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var getTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}

	slog.InfoContext(ctx, "treasury rate table loaded",
		"published", table.Published,
		"duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "currency conversion failed",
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
