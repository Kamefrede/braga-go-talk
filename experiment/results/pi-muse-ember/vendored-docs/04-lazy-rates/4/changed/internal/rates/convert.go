package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table on first use, at most once for
// the life of the process. Every caller receives the same table, or the
// same error if loading failed. sync.OnceValues (Go 1.21) captures exactly
// this lazy, load-once pattern, and is safe for concurrent callers.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury rate table", "error", err)
		return Table{}, err
	}
	slog.Info("loaded treasury rate table", slog.Time("published", table.Published))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "converting amount failed", "from", amount, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "converting amount failed", "from", amount, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted", "from", amount, "to", converted, "rate", rate)
	return converted, nil
}
