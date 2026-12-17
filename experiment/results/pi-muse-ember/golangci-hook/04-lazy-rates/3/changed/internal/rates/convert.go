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

// loadTable loads the treasury rate table lazily, on first use, and at
// most once for the life of the process. Every caller shares the same
// table, or the same error if loading failed: sync.OnceValues memoizes
// both return values, so a failed load is never retried.
var loadTable = sync.OnceValues(func() (Table, error) {
	// The loader runs on behalf of whichever caller happens to be first,
	// so there is no caller's context to log against here.
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"load-duration", time.Since(start),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return domain.Money{}, err
	}
	if amount.Amount < 0 {
		err := fmt.Errorf("rates: %w", domain.ErrInvalidAmount)
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", string(amount.Currency),
			"to-currency", string(to),
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", string(amount.Currency),
			"to-currency", string(to),
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", string(amount.Currency),
			"to-currency", string(to),
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", string(amount.Currency),
		"to-currency", string(to),
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
