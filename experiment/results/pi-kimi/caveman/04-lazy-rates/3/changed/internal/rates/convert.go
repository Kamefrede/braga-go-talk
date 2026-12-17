package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var loadTableOnce = sync.OnceValues(func() (Table, error) {
	slog.Info("loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTableOnce()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rate table unavailable", "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.WarnContext(ctx, "currency conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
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
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
	)
	return converted, nil
}
