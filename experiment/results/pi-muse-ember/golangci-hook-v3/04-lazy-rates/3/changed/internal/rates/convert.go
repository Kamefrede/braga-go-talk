package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury rates on first use and caches the
// result for the life of the process. sync.OnceValues guarantees the
// loader runs exactly once: every caller receives the same table, or,
// if loading failed, the same error. It is deliberately not loaded at
// startup (or package initialization), as LoadTable is slow; the load
// is not tied to any single caller's context, hence context.Background
// for the once-only load logging.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	slog.InfoContext(context.Background(), "loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rates loaded",
		"published", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate)
	return converted, nil
}
