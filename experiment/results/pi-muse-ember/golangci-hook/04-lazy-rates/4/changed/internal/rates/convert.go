package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily, on first use, and at most
// once for the life of the process. Every caller shares the same table,
// or the same error if loading failed.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury exchange rates")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury exchange rates failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "treasury exchange rates loaded", "published-at", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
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
		"rate", rate,
	)
	return converted, nil
}
