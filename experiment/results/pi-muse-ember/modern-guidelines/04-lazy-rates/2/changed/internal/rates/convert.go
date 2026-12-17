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
// only once for the life of the process. sync.OnceValues memoizes both the
// table and any error returned while loading it, so every caller observes
// the same result. The loader deliberately takes no context: one caller's
// cancellation must not affect the table shared by all callers.
var loadTreasuryTable = sync.OnceValues(func() (Table, error) {
	logger := slog.Default()
	logger.Info("loading treasury rate table")
	start := time.Now()

	table, err := LoadTable()
	if err != nil {
		logger.Error("loading treasury rate table failed",
			"error", err,
			slog.Duration("duration", time.Since(start)),
		)
		return table, err
	}

	logger.Info("loaded treasury rate table",
		"published", table.Published.Format(time.DateOnly),
		slog.Duration("duration", time.Since(start)),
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
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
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
