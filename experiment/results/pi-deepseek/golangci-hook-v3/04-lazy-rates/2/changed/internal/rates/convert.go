package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table at most once for the life of the
// process. Every caller gets the same table, or the same error if loading
// failed.
var loadTable = sync.OnceValues(LoadTable)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "exchange rate table unavailable", "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	result := domain.Money{Amount: converted, Currency: to}
	slog.DebugContext(ctx, "currency converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted,
	)
	return result, nil
}
