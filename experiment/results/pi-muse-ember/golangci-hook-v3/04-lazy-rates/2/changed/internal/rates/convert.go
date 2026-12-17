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

// loadTreasuryTable loads the treasury rate table on first use and caches
// the result for the life of the process: every caller receives the same
// table, or the same error if loading failed. sync.OnceValues runs the
// loader at most once, even under concurrent first use.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Default().InfoContext(context.Background(), "loading treasury rates")

	table, err := LoadTable()
	if err != nil {
		err = fmt.Errorf("rates: loading treasury table: %w", err)
		slog.Default().ErrorContext(context.Background(), "treasury rates failed to load", "error", err)
		return Table{}, err
	}

	slog.Default().InfoContext(context.Background(), "treasury rates loaded",
		"published", table.Published.Format(time.DateOnly),
		"load-duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTreasuryTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
