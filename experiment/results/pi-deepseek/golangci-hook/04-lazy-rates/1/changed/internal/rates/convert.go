package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury table lazily, exactly once for the life of
// the process. Every caller receives the same table, or the same error if the
// load failed.
var treasuryTable = sync.OnceValues(loadTable)

func loadTable() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(context.Background(), "loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.Default().InfoContext(context.Background(), "treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"load-duration", time.Since(start))
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "converting money failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err)
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	result := domain.Money{Amount: converted, Currency: to}
	slog.Default().DebugContext(ctx, "money converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted)
	return result, nil
}
