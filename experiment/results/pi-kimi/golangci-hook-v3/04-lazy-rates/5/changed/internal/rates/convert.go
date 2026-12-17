package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var loadTable = sync.OnceValues(LoadTable)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	slog.DebugContext(ctx, "loading treasury rate table")
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed", "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "looking up treasury rate failed",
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
		"from-amount", amount.Amount,
		"to-currency", converted.Currency,
		"to-amount", converted.Amount,
		"rate", rate,
		"published", table.Published,
	)
	return converted, nil
}
