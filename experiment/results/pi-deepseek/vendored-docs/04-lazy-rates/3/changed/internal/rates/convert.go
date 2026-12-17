package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rates lazily, at most once for the lifetime of
// the process. Every caller receives the same table or the same error.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury rates", "error", err)
		return Table{}, err
	}
	slog.Info("treasury rates loaded", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.DebugContext(ctx, "converted amount",
			"from-currency", amount.Currency,
			"to-currency", to,
			"from-amount", amount.Amount,
			"to-amount", converted.Amount,
			"rate", rate,
			"published", table.Published,
		)
	}
	return converted, nil
}
